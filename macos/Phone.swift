import AppKit
import Darwin

let root = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Application Support/Blueitz", isDirectory:true)
let sdk = root.appendingPathComponent("SDK")
let android = root.appendingPathComponent("Android")
let avd = android.appendingPathComponent("avd/Blueitz.avd")
let registry = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Caches/TemporaryItems/avd/running")
let traceFile = root.appendingPathComponent("Logs/Blueitz.log")
let input = DispatchQueue(label:"dev.blueitz.input",qos:.userInteractive)
let actions = DispatchQueue(label:"dev.blueitz.commands",qos:.userInitiated)
let worker = DispatchQueue(label:"dev.blueitz.engine",qos:.userInitiated)
func mainThread(_ task:@escaping ()->Void) { DispatchQueue.main.async(execute:task) }
func key(_ name:String, _ state:Int32 = 2) { input.async { _ = BZKey(name,state) } }

private func config(_ file:URL)->[String:String] {
    var d = [String:String]()
    guard let src = try? String(contentsOf:file,encoding:.utf8) else {return d}
    for row in src.split(whereSeparator:{$0.isNewline}) {
        let pair=row.split(separator:"=",maxSplits:1)
        if pair.count == 2 { d[String(pair[0])] = String(pair[1]) }
    }
    return d
}
private func available(_ port:Int)->Bool {
    let fd=socket(AF_INET,SOCK_STREAM,0)
    if fd < 0 {return false}
    defer {close(fd)}
    var a=sockaddr_in()
    a.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
    a.sin_family = sa_family_t(AF_INET)
    a.sin_addr.s_addr = inet_addr("127.0.0.1")
    a.sin_port = UInt16(port).bigEndian
    return withUnsafePointer(to:&a) {p in
        p.withMemoryRebound(to:sockaddr.self,capacity:1) {
            Darwin.bind(fd,$0,socklen_t(MemoryLayout<sockaddr_in>.size))==0
        }
    }
}

struct Endpoint {
    let pid:Int32, port:Int32, serial:String, token:String
    static func locate(_ expected:Int32?=nil)->Endpoint? {
        for f in (try? FileManager.default.contentsOfDirectory(at:registry,includingPropertiesForKeys:nil)) ?? [] {
            let name = f.deletingPathExtension().lastPathComponent
            guard name.hasPrefix("pid_"), let pid=Int32(name.dropFirst(4)), pid>1, (expected == nil || expected == pid), kill(pid,0)==0 else {continue}
            let d=config(f)
            guard d["avd.dir"]==avd.path, d["launcher.dir"]==sdk.appendingPathComponent("emulator").path, d["avd.name"]=="Blueitz",
                  let p=d["grpc.port"].flatMap(Int32.init),let token=d["grpc.token"],!token.isEmpty,let serial=d["port.serial"].flatMap(Int.init) else {continue}
            return Endpoint(pid:pid,port:p,serial:"emulator-\(serial)",token:token)
        }
        return nil
    }
}

private var environment:[String:String] {
    var env=ProcessInfo.processInfo.environment
    for name in ["ANDROID_SERIAL","ADB_SERVER_SOCKET","ANDROID_ADB_SERVER_PORT","ANDROID_SDK_HOME","ANDROID_EMULATOR_USE_SYSTEM_LIBS","ADB_VENDOR_KEYS"] {env.removeValue(forKey:name)}
    env["ANDROID_SDK_ROOT"]=sdk.path
    env["ANDROID_HOME"]=sdk.path
    env["ANDROID_USER_HOME"]=android.path
    env["ANDROID_EMULATOR_HOME"]=android.path
    env["ANDROID_AVD_HOME"]=android.appendingPathComponent("avd").path
    env["PATH"]=sdk.appendingPathComponent("platform-tools").path+":/usr/bin:/bin:/usr/sbin:/sbin"
    return env
}

struct CommandResult {
    let ok:Bool
    let text:String
}
@discardableResult func adb(_ args:[String],timeout:Double=20)->CommandResult {
    guard let e=Endpoint.locate() else {return CommandResult(ok:false,text:"Your phone is offline.")}
    let p=Process()
    p.environment=environment
    p.executableURL=sdk.appendingPathComponent("platform-tools/adb")
    p.arguments=["-s",e.serial]+args
    let io=Pipe()
    p.standardOutput=io
    p.standardError=io
    p.standardInput=FileHandle.nullDevice
    do {try p.run()} catch {return CommandResult(ok:false,text:error.localizedDescription)}
    let deadline=DispatchWorkItem { if p.isRunning { p.terminate() } }
    DispatchQueue.global().asyncAfter(deadline:.now()+timeout,execute:deadline)
    let out=io.fileHandleForReading.readDataToEndOfFile()
    p.waitUntilExit()
    deadline.cancel()
    return CommandResult(ok:p.terminationStatus == 0,text:String(decoding:out,as:UTF8.self).trimmingCharacters(in:.whitespacesAndNewlines))
}

final class Engine {
    var process:Process?
    var endpoint:Endpoint?
    var onStage:((String)->Void)?
    var onFailure:((String)->Void)?
    var onBoot:(()->Void)?
    var shuttingDown=false
    var booted=false
    var connected=false
    var startTime=Date()
    var lastSuccess=Date()
    var pending=false
    var timer:Timer?
    var retries=0
    private var streaming=true

    func setVisible(_ visible:Bool) {
        guard connected, booted, !shuttingDown, visible != streaming else {return}
        streaming=visible
        BZSetVisible(visible ? 1:0)
    }

    private func scheduleChecks() {
        timer?.invalidate()
        let delay:TimeInterval = booted ? 12 : 0.7
        timer=Timer.scheduledTimer(withTimeInterval:delay,repeats:true) { [weak self] _ in self?.tick() }
        timer?.tolerance=booted ? 2.0 : 0.08
    }

    func start() {
        booted=false
        streaming=true
        connected=false
        startTime=Date()
        lastSuccess=startTime
        retries=0
        timer?.invalidate()
        if let existing=Endpoint.locate() {
            endpoint=existing
            onStage?("Connecting to your phone")
        } else {
            endpoint=nil
            let fm=FileManager.default
            let emu=sdk.appendingPathComponent("emulator/emulator")
            guard fm.isExecutableFile(atPath:emu.path),fm.isExecutableFile(atPath:sdk.appendingPathComponent("platform-tools/adb").path),
                  fm.fileExists(atPath:sdk.appendingPathComponent("system-images/android-37.0/google_apis_playstore/arm64-v8a/system.img").path) else {
                fail("The Android runtime is missing. Restore the SDK folder in Blueitz’s Application Support folder.");return
            }
            let firstBoot = fm.fileExists(atPath:avd.appendingPathComponent("first-boot").path)
            guard fm.fileExists(atPath:avd.appendingPathComponent("config.ini").path),
                  firstBoot || ["userdata-qemu.img","userdata-qemu.img.qcow2","encryptionkey.img","encryptionkey.img.qcow2"].allSatisfy({fm.fileExists(atPath:avd.appendingPathComponent($0).path)}) else {
                fail("Part of your saved phone is missing. Restore the Android folder from a backup to keep your existing data.");return
            }
            guard let port=([5578,5576,5574,5572,5570,5568,5566,5564,5562,5560,5558,5556,5554,5580,5582,5584,5586]).first(where:{available($0) && available($0+1)}),
                  let grpc=(Int.random(in:21000...35000)...36000).first(where:available) else {
                fail("No local Android connection is available. Close another emulator and retry.");return
            }
            do {
                try fm.createDirectory(at:traceFile.deletingLastPathComponent(),withIntermediateDirectories:true)
                if fm.fileExists(atPath:traceFile.path) {
                    let prev=traceFile.deletingLastPathComponent().appendingPathComponent("Previous.log")
                    try? fm.removeItem(at:prev)
                    try? fm.moveItem(at:traceFile,to:prev)
                }
                fm.createFile(atPath:traceFile.path,contents:nil,attributes:[.posixPermissions:0o600])
                let log=try FileHandle(forWritingTo:traceFile)
                defer {try? log.close()}
                let proc=Process()
                proc.executableURL=emu
                proc.currentDirectoryURL=root
                proc.environment=environment
                proc.arguments=["@Blueitz","-no-window","-gpu","host","-vsync-rate","60","-no-boot-anim","-no-snapshot","-no-metrics","-port",String(port),"-grpc",String(grpc),"-grpc-use-token"]
                proc.standardInput=FileHandle.nullDevice
                proc.standardOutput=log
                proc.standardError=log
                proc.qualityOfService = .userInitiated
                try proc.run()
                process=proc
                onStage?("Starting Android")
            } catch {fail(error.localizedDescription);return}
        }
        scheduleChecks()
        tick()
    }

    func tick() {
        if shuttingDown || pending {return}
        if let p=process, !p.isRunning {
            process=nil
            fail("Android stopped. Retry to open your saved phone. The startup log has more details.");return
        }
        if let e=endpoint, kill(e.pid,0) != 0 {
            fail("Android stopped. Retry to open your saved phone.");return
        }
        if endpoint==nil {endpoint=Endpoint.locate(process?.processIdentifier)}
        guard let e=endpoint else {
            if Date().timeIntervalSince(startTime)>100 {fail("Android hasn’t opened a display. Check the startup log or retry.")}
            return
        }
        if !connected {
            connected=BZConnect(e.port,e.token)==1
            if !connected {fail("Couldn’t connect to the Android display.");return}
            if !streaming {BZSetVisible(0)}
            if !booted {onStage?("Opening your phone")}
        }
        pending=true
        worker.async {
            let result=BZStatus()
            mainThread {
                self.pending=false
                if self.shuttingDown || self.timer==nil {return}
                if result<0 {
                    if Date().timeIntervalSince(self.lastSuccess)>30 {
                        self.connected=false
                        self.retries+=1
                        self.lastSuccess=Date()
                        if self.retries>2 {self.fail("Android stopped responding. Retry to reconnect to the same phone.")}
                    }
                    return
                }
                self.lastSuccess=Date()
                self.retries=0
                if result==1 && !self.booted {
                    try? FileManager.default.removeItem(at:avd.appendingPathComponent("first-boot"))
                    self.booted=true
                    self.scheduleChecks()
                    self.onBoot?()
                }
                if result==0 && !self.booted && Date().timeIntervalSince(self.startTime)>30 {self.onStage?("Waiting for Android to finish starting")}
            }
        }
    }

    func fail(_ message:String) {
        timer?.invalidate()
        timer=nil
        BZDisconnect()
        connected=false
        onFailure?(message)
    }

    func stop(then:@escaping ()->Void) {
        shuttingDown=true
        timer?.invalidate()
        timer=nil
        let original=endpoint ?? Endpoint.locate(process?.processIdentifier)
        let owned=process
        worker.async {
            if let e=original, kill(e.pid,0)==0 {
                if !self.connected {_ = BZConnect(e.port,e.token)}
                if self.booted {adb(["shell","sync"],timeout:6)}
                _ = BZShutdown()
            } else if let proc=owned,proc.isRunning {
                proc.terminate()
            }
            BZDisconnect()
            for i in 0..<300 {
                if let proc=owned {
                    if !proc.isRunning {break}
                    if i==180 {proc.terminate()}
                } else if let pid=original?.pid {
                    if kill(pid,0) != 0 {break}
                    if i==180, Endpoint.locate(pid) != nil { _ = kill(pid,SIGTERM) }
                } else {break}
                Thread.sleep(forTimeInterval:0.1)
            }
            mainThread { self.process=nil; self.endpoint=nil; then() }
        }
    }
}
