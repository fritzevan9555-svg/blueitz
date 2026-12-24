import AppKit
import UniformTypeIdentifiers

final class Blueitz: NSObject, NSApplicationDelegate, NSWindowDelegate, NSMenuItemValidation {
    var window:NSWindow!
    let shell=Shell(frame:.zero)
    let engine=Engine()
    var phone:PhoneDisplay { shell.phone }
    var isQuitting=false
    var isLandscape=false
    var portraitSize=NSSize(width:376,height:804)
    var openQueue=[URL]()
    var phoneMenu=NSMenu(title:"Phone")
    var titleHeight:CGFloat {84}
    let defaults=UserDefaults.standard

    func applicationDidFinishLaunching(_ notification:Notification) {
        NSApp.appearance=NSAppearance(named:.darkAqua)
        makeMenu()
        let area=NSScreen.main?.visibleFrame ?? NSRect(x:0,y:0,width:1200,height:800)
        let h=floor(min(824,area.height-22))
        portraitSize=NSSize(width:floor((h-titleHeight)/2)+16,height:h)
        var start=NSRect(origin:.zero,size:portraitSize)
        start.origin=NSPoint(x:floor(area.midX-start.width/2),y:floor(area.midY-start.height/2))
        if let saved=defaults.string(forKey:"PortraitFrame") {
            let r=NSRectFromString(saved)
            if r.width>=266 && r.height>=530 && NSScreen.screens.contains(where:{$0.visibleFrame.contains(r)}) {
                start=r; portraitSize=r.size
            }
        }
        window=NSWindow(contentRect:start,styleMask:[.titled,.closable,.miniaturizable,.resizable,.fullSizeContentView],backing:.buffered,defer:false)
        window.isReleasedWhenClosed=false
        window.title="Blueitz"
        window.titleVisibility = .hidden
        window.titlebarAppearsTransparent=true
        window.titlebarSeparatorStyle = .none
        window.isMovableByWindowBackground=true
        window.backgroundColor = .slate
        window.collectionBehavior=[.fullScreenPrimary]
        window.minSize=NSSize(width:266,height:484)
        window.delegate=self
        window.contentView=shell
        window.setFrame(start,display:false)
        shell.setup(self)
        shell.pinned=defaults.bool(forKey:"Pinned")
        engine.onStage={ [weak self] text in self?.shell.loading(text) }
        engine.onFailure={ [weak self] reason in self?.shell.loading(reason,failure:true) }
        engine.onBoot={ [weak self] in self?.presentIfReady() }
        phone.frameChanged={ [weak self] in self?.imageChanged() }
        phone.dropped={ [weak self] urls in self?.receive(urls) }
        show()
        engine.start()
    }
    func presentIfReady() {
        guard !isQuitting,engine.booted,phone.lastImage != nil,!phone.ready,!shell.error else {return}
        shell.showPhone()
        updateDisplay()
        if !openQueue.isEmpty {let urls=openQueue;openQueue=[];receive(urls)}
    }
    func imageChanged() {
        if isLandscape != phone.landscape {
            if !isLandscape && !window.styleMask.contains(.fullScreen) {portraitSize=window.frame.size}
            isLandscape=phone.landscape
            if !window.styleMask.contains(.fullScreen) {fit()}
            shell.needsLayout=true
        }
        presentIfReady()
    }
    @objc func fit() {
        if window.styleMask.contains(.fullScreen) {return}
        let area=(window.screen ?? NSScreen.main)!.visibleFrame
        var r=window.frame
        let center=NSPoint(x:r.midX,y:r.midY)
        let ratio:CGFloat=isLandscape ? 2:0.5
        let naturalWidth=isLandscape ? (portraitSize.height-titleHeight):portraitSize.width-16
        let width=floor(min(naturalWidth,area.width-32,(area.height-titleHeight-12)*ratio))
        let height=floor(width/ratio)
        window.minSize=isLandscape ? NSSize(width:476,height:314):NSSize(width:266,height:484)
        r.size=NSSize(width:width+16,height:height+titleHeight)
        r.origin.x=floor(max(area.minX,min(center.x-r.width/2,area.maxX-r.width)))
        r.origin.y=floor(max(area.minY,min(center.y-r.height/2,area.maxY-r.height)))
        window.setFrame(r,display:true)
    }
    func windowWillResize(_ sender:NSWindow,to frameSize:NSSize)->NSSize {
        guard sender.inLiveResize,!sender.styleMask.contains(.fullScreen) else {return frameSize}
        let aspect:CGFloat=isLandscape ? 2:0.5
        let area=sender.screen?.visibleFrame ?? NSScreen.main!.visibleFrame
        let changeX=abs(frameSize.width-sender.frame.width)
        let changeY=abs(frameSize.height-sender.frame.height)*aspect
        let want=(changeX>changeY ? frameSize.width-16:(frameSize.height-titleHeight)*aspect)
        let width=max(sender.minSize.width-16,min(want,area.width-16,(area.height-titleHeight)*aspect))
        return NSSize(width:round(width)+16,height:round(width/aspect)+titleHeight)
    }
    func windowDidEndLiveResize(_ notification:Notification) {
        if !isLandscape {portraitSize=window.frame.size}
        remember()
    }
    func windowDidMove(_ notification:Notification) {remember()}
    func remember() {
        if window != nil && !isLandscape && !window.styleMask.contains(.fullScreen) && window.isVisible {
            defaults.set(NSStringFromRect(window.frame),forKey:"PortraitFrame")
        }
    }
    private var pauseDisplay:DispatchWorkItem?
    private func updateDisplay() {
        pauseDisplay?.cancel()
        pauseDisplay=nil
        guard !isQuitting, phone.ready, let window=window else {return}
        if window.occlusionState.contains(.visible) && !window.isMiniaturized && !NSApp.isHidden {
            engine.setVisible(true)
        } else {
            // Avoid restarting streams during brief window switches and resize animations.
            let pause=DispatchWorkItem { [weak self] in self?.engine.setVisible(false) }
            pauseDisplay=pause
            DispatchQueue.main.asyncAfter(deadline:.now()+0.45,execute:pause)
        }
    }
    func windowDidChangeOcclusionState(_ notification:Notification) {updateDisplay()}
    func windowDidMiniaturize(_ notification:Notification) {updateDisplay()}
    func windowDidDeminiaturize(_ notification:Notification) {updateDisplay()}
    func applicationDidHide(_ notification:Notification) {updateDisplay()}
    func applicationDidUnhide(_ notification:Notification) {updateDisplay()}
    func windowDidResignKey(_ notification:Notification){ phone.releaseAll() }
    func windowShouldClose(_ sender:NSWindow)->Bool {
        if !isQuitting {NSApp.terminate(nil)}
        return false
    }
    func applicationShouldTerminate(_ sender:NSApplication)->NSApplication.TerminateReply {
        if isQuitting {return .terminateLater}
        isQuitting=true
        remember()
        phone.releaseAll()
        shell.loading("Saving your phone")
        engine.stop { NSApp.reply(toApplicationShouldTerminate:true) }
        return .terminateLater
    }
    func applicationShouldHandleReopen(_ sender:NSApplication,hasVisibleWindows flag:Bool)->Bool {show();return true}
    func application(_ sender:NSApplication,open urls:[URL]) {
        if window != nil {show()}
        if phone.ready {receive(urls)} else {openQueue+=urls}
    }
    @objc func show() {
        if window.isMiniaturized {window.deminiaturize(nil)}
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps:true)
    }
    @objc func retry() {
        if isQuitting {return}
        phone.lastImage=nil
        shell.loading("Reconnecting")
        engine.start()
    }
    @objc func togglePin() {shell.pinned.toggle();defaults.set(shell.pinned,forKey:"Pinned")}
    @objc func showLog() { NSWorkspace.shared.activateFileViewerSelecting([traceFile]) }
    @objc func showStorage() {NSWorkspace.shared.open(root)}
    @objc func rotate() {
        guard phone.ready else {return}
        let angle:Int32=isLandscape ? 0:90
        input.async {if BZRotate(angle)==0 { mainThread {self.shell.message("Rotation unavailable")} }}
    }

    @discardableResult func item(_ menu:NSMenu,_ title:String,_ sel:Selector,_ key:String="",mods:NSEvent.ModifierFlags = .command,_ system:Bool=false,_ icon:String?=nil)->NSMenuItem {
        let i=menu.addItem(withTitle:title,action:sel,keyEquivalent:key)
        if !system {i.target=self}
        if !key.isEmpty {i.keyEquivalentModifierMask=mods}
        if let icon=icon {i.image=symbol(icon,14)}
        return i
    }
    func attach(_ menu:NSMenu,_ bar:NSMenu) {
        let i=NSMenuItem(title:menu.title,action:nil,keyEquivalent:"")
        bar.addItem(i)
        i.submenu=menu
    }
    func makeMenu() {
        let bar=NSMenu(),app=NSMenu(title:"Blueitz"),file=NSMenu(title:"File"),edit=NSMenu(title:"Edit"),view=NSMenu(title:"Window")
        for m in [app,file,edit,phoneMenu,view] {attach(m,bar)}
        item(app,"About Blueitz",#selector(about))
        app.addItem(.separator())
        item(app,"Hide Blueitz",#selector(NSApplication.hide(_:)),"h",mods:.command,true)
        item(app,"Hide Others",#selector(NSApplication.hideOtherApplications(_:)),"h",mods:[.option,.command],true)
        item(app,"Show All",#selector(NSApplication.unhideAllApplications(_:)),"",mods:[],true)
        app.addItem(.separator())
        item(app,"Quit Blueitz",#selector(NSApplication.terminate(_:)),"q",mods:.command,true)
        item(file,"Install APK…",#selector(chooseAPK),"o")
        item(file,"Send Files to Downloads…",#selector(sendFiles),"i")
        item(file,"Save Screenshot…",#selector(saveScreenshot),"s",mods:[.shift,.command])
        file.addItem(.separator())
        item(file,"Show Blueitz Data in Finder",#selector(showStorage))
        item(file,"Show Startup Log",#selector(showLog))
        file.addItem(.separator())
        item(file,"Close Phone",#selector(NSWindow.performClose(_:)),"w",mods:.command,true)
        item(edit,"Copy from Android",#selector(copyPhone),"c")
        item(edit,"Paste into Android",#selector(pastePhone),"v")
        item(edit,"Select All on Android",#selector(selectPhone),"a")
        func device(_ name:String,_ text:String,_ icon:String,_ k:String="") {
            let i=item(phoneMenu,name,#selector(deviceAction(_:)),k,mods:.command,false,icon)
            i.representedObject=text
        }
        device("Back","GoBack","chevron.left","[")
        device("Home","GoHome","circle","1")
        device("Recent Apps","AppSwitch","rectangle.on.rectangle","2")
        phoneMenu.addItem(.separator())
        device("Google Play Store","Play","play","3")
        device("Files","Files","folder","4")
        device("Storage","Storage","internaldrive")
        device("Android Settings","Settings","gearshape",",")
        device("Notifications","Notifications","bell","5")
        phoneMenu.addItem(.separator())
        item(phoneMenu,"Rotate",#selector(rotate),"r",mods:.command,false,"rotate.right")
        device("Volume Up","Up","speaker.wave.3","=")
        device("Volume Down","Down","speaker.wave.1","-")
        device("Mute or Unmute","Mute","speaker.slash")
        device("Lock or Wake","Power","power","l")
        item(view,"Minimize",#selector(NSWindow.performMiniaturize(_:)),"m",mods:.command,true)
        item(view,"Fit Phone",#selector(fit),"0")
        item(view,"Keep on Top",#selector(togglePin),"t")
        item(view,"Enter Full Screen",#selector(NSWindow.toggleFullScreen(_:)),"f",mods:[.control,.command],true)
        NSApp.mainMenu=bar
        NSApp.windowsMenu=view
    }
    func validateMenuItem(_ menuItem:NSMenuItem)->Bool {
        switch menuItem.action {
        case #selector(togglePin):menuItem.state=shell.pinned ? .on:.off;return true
        case #selector(showStorage),#selector(showLog),#selector(about),#selector(fit):return true
        default:return phone.ready
        }
    }
    func controls() {
        let p=shell.more!
        phoneMenu.popUp(positioning:nil,at:NSPoint(x:p.bounds.width-208,y:-2),in:p)
    }
    @objc func deviceAction(_ sender:NSMenuItem) {
        guard let value=sender.representedObject as? String,phone.ready else {return}
        let intents:[String:[String]]=[
            "Play":["am","start","-a","android.intent.action.MAIN","-c","android.intent.category.LAUNCHER","-p","com.android.vending"],
            "Files":["am","start","-a","android.intent.action.MAIN","-c","android.intent.category.APP_FILES"],
            "Storage":["am","start","-a","android.settings.INTERNAL_STORAGE_SETTINGS"],
            "Settings":["am","start","-a","android.settings.SETTINGS"],
            "Notifications":["cmd","statusbar","expand-notifications"],
            "Up":["input","keyevent","24"],"Down":["input","keyevent","25"],"Mute":["input","keyevent","164"]]
        guard let args=intents[value] else {key(value);return}
        actions.async {
            let r=adb(["shell"]+args)
            if !r.ok || r.text.contains("Error:") { mainThread {self.shell.message("Android couldn’t open this control")} }
        }
    }
    @objc func about() {
        let info=NSAlert()
        info.messageText="Blueitz"
        info.informativeText="Your Android 17 phone on this Mac.\n\nClick to tap and drag to swipe. Right-click to go back. Hold Option and drag to pinch. Drop files onto the screen to send them to Downloads.\n\nMinimize the window to keep Android running. Close it or press ⌘Q to shut down and keep your apps, files and settings."
        info.addButton(withTitle:"Done")
        info.addButton(withTitle:"Show Data Folder")
        info.beginSheetModal(for:window) { r in if r == .alertSecondButtonReturn {self.showStorage()} }
    }
    @objc func pastePhone() {
        guard let text=NSPasteboard.general.string(forType:.string),!text.isEmpty,text.utf8.count<900000 else {shell.message("Copy some text on your Mac first");return}
        input.async {
            let ok=BZSetClip(text)==1
            if ok {
                actions.async {Thread.sleep(forTimeInterval:0.08);adb(["shell","input","keyevent","279"])}
            } else {mainThread {self.shell.message("Paste unavailable")}}
        }
    }
    @objc func copyPhone() {
        actions.async {
            adb(["shell","input","keyevent","278"])
            Thread.sleep(forTimeInterval:0.15)
            guard let value=BZGetClip() else {mainThread{self.shell.message("Copy unavailable")};return}
            let text=String(cString:value)
            free(value)
            mainThread {
                if text.isEmpty {self.shell.message("Select text on Android first");return}
                NSPasteboard.general.clearContents()
                NSPasteboard.general.setString(text,forType:.string)
                self.shell.message("Copied to Mac")
            }
        }
    }
    @objc func selectPhone() {actions.async {adb(["shell","input","keycombination","113","29"])}}
    @objc func saveScreenshot() {
        guard let cg=phone.lastImage else {return}
        let panel=NSSavePanel()
        panel.allowedContentTypes=[.png]
        let df=DateFormatter();df.dateFormat="yyyy-MM-dd HH.mm.ss"
        panel.nameFieldStringValue="Blueitz "+df.string(from:Date())+".png"
        panel.beginSheetModal(for:window) {response in
            guard response == .OK,let url=panel.url else {return}
            do {
                guard let data=NSBitmapImageRep(cgImage:cg).representation(using:.png,properties:[:]) else {throw CocoaError(.fileWriteUnknown)}
                try data.write(to:url,options:.atomic)
                self.shell.message("Screenshot saved")
            } catch {self.alert("Couldn’t save screenshot",error.localizedDescription)}
        }
    }
    func alert(_ title:String,_ body:String) {
        let a=NSAlert()
        a.messageText=title
        a.informativeText=body
        a.beginSheetModal(for:window)
    }
    @objc func chooseAPK(){choose(.install)}
    @objc func sendFiles(){choose(.downloads)}
    enum Destination {case install,downloads,automatic}
    func choose(_ dest:Destination) {
        let p=NSOpenPanel()
        p.allowsMultipleSelection=true
        p.canChooseDirectories=false
        p.prompt=dest == .install ? "Install":"Send"
        p.title=dest == .install ? "Install Android apps":"Send to Downloads"
        if dest == .install, let apk=UTType(filenameExtension:"apk") {p.allowedContentTypes=[apk]}
        p.beginSheetModal(for:window){r in
            if r == .OK { self.receive(p.urls,dest:dest) }
        }
    }
    func receive(_ urls:[URL],dest:Destination = .automatic) {
        let files=urls.filter{$0.isFileURL && (try? $0.resourceValues(forKeys:[.isRegularFileKey]).isRegularFile)==true}
        if files.isEmpty {shell.message("Choose a file to send");return}
        if dest == .automatic && files.contains(where:{$0.pathExtension.lowercased()=="apk"}) {
            let a=NSAlert()
            a.messageText="Install Android apps?"
            a.informativeText="Blueitz will install the selected APKs on your phone. An installed app with the same package name may be updated. Only install apps you trust."
            a.addButton(withTitle:"Install")
            a.addButton(withTitle:"Cancel")
            a.beginSheetModal(for:window) {r in if r == .alertFirstButtonReturn {self.transfer(files,dest)}}
        } else {transfer(files,dest)}
    }
    func transfer(_ urls:[URL],_ dest:Destination) {
        shell.message("Transferring to Android…",seconds:150)
        actions.async {
            var errors=[String]()
            var apps=0
            let target="/sdcard/Download/"
            for url in urls {
                let install=dest == .install || (dest == .automatic && url.pathExtension.lowercased()=="apk")
                let r:CommandResult
                if install {
                    r=adb(["install","-r",url.path],timeout:240)
                    apps+=1
                } else {
                    var n=url.lastPathComponent
                    let quoted="'"+(target+n).replacingOccurrences(of:"'",with:"'\\''")+"'"
                    if adb(["shell","test","-e",quoted]).ok {n=String(UUID().uuidString.prefix(6))+"-"+n}
                    r=adb(["push",url.path,target+n],timeout:600)
                }
                if !r.ok || (install && !r.text.contains("Success")) {errors.append(url.lastPathComponent+"\n"+String(r.text.suffix(380)))}
            }
            let msg=apps==urls.count ? (apps==1 ? "App installed":"Apps installed") : "Sent to Downloads"
            let issues=errors.joined(separator:"\n\n")
            mainThread {
                self.shell.message(issues.isEmpty ? msg:"Transfer incomplete")
                if !issues.isEmpty {self.alert("Couldn’t transfer every file",issues)}
            }
        }
    }
}

let application=NSApplication.shared
let delegate=Blueitz()
application.setActivationPolicy(.regular)
application.delegate=delegate
application.run()
