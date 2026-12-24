import AppKit

private weak var activeDisplay:PhoneDisplay?

@_cdecl("BZFrameReady")
func frameReady() {
    DispatchQueue.main.async {
        var width:Int32=0,height:Int32=0,rotation:Int32=0
        guard let ptr=BZRead(&width,&height,&rotation) else {return}
        let w=Int(width),h=Int(height)
        // Let Core Graphics release the native frame when the layer is done with it.
        guard let provider=CGDataProvider(dataInfo:nil,data:ptr,size:w*h*4,releaseData:{ _,bytes,count in
            BZRelease(UnsafeMutableRawPointer(mutating:bytes),count)
        }) else {BZRelease(ptr,w*h*4);return}
        guard let activeDisplay=activeDisplay, let image=CGImage(width:w,height:h,bitsPerComponent:8,bitsPerPixel:32,bytesPerRow:w*4,
                                space:PhoneDisplay.space,bitmapInfo:CGBitmapInfo(rawValue:CGImageAlphaInfo.noneSkipLast.rawValue),
                                provider:provider,decode:nil,shouldInterpolate:true,intent:.defaultIntent) else {return}
        activeDisplay.displayImage(image,rotation)
    }
}

// Move updates are replaceable only while queued. Touch-down and release always
// have their own slots on the shared serial input queue, as do keys and rotation.
private final class TouchQueue {
    private struct Sample {
        let x, y: Int32
        let pressed, multi: Bool
        func send() {
            _ = BZTouch(x, y, pressed ? 1 : 0, multi ? 719-x : -1, multi ? 1439-y : -1)
        }
    }
    private final class Move {
        var value: Sample
        init(_ value: Sample) { self.value = value }
    }
    private let lock = NSLock()
    private var pending: Move?
    private var pressing = false

    func send(_ x: Int32, _ y: Int32, pressed: Bool, multi: Bool) {
        let event = Sample(x:x, y:y, pressed:pressed, multi:multi)
        lock.lock()
        defer { lock.unlock() }
        if !pressing || !pressed {
            pressing = pressed
            pending = nil
            input.async { event.send() }
        } else if let queued = pending {
            queued.value = event
        } else {
            let queued = Move(event)
            pending = queued
            input.async { [self] in
                lock.lock()
                if pending === queued { pending = nil }
                let latest = queued.value
                lock.unlock()
                latest.send()
            }
        }
    }
}

final class PhoneDisplay:NSView {
    private let touches = TouchQueue()
    static let space=CGColorSpace(name:CGColorSpace.sRGB)!
    // Run at interactive QoS only during animation. No permanent display timer,
    // no idle frame polling, and no power assertion while the window is hidden.
    private var animationActivity: NSObjectProtocol?
    private var lastFrameTime: CFTimeInterval = 0
    private func noteFrame() {
        let now = CACurrentMediaTime()
        let continuous = now - lastFrameTime < 0.080
        lastFrameTime = now
        if continuous && animationActivity == nil && window?.occlusionState.contains(.visible) == true {
            animationActivity = ProcessInfo.processInfo.beginActivity(
                options:[.userInitiatedAllowingIdleSystemSleep, .latencyCritical],
                reason:"Display Android animations and respond to touch at 60 Hz")
            checkIdle()
        }
    }
    private func checkIdle() {
        DispatchQueue.main.asyncAfter(deadline:.now()+0.35) { [self] in
            guard let activity = animationActivity else {return}
            if CACurrentMediaTime() - lastFrameTime < 0.25 && window?.occlusionState.contains(.visible) == true {
                checkIdle()
            } else {
                ProcessInfo.processInfo.endActivity(activity)
                animationActivity = nil
            }
        }
    }
    var frameChanged:(()->Void)?
    var dropped:(([URL])->Void)?
    var ready=false
    var lastImage:CGImage?
    var rotation:Int32=0
    var down=false
    var two=false
    var held=[UInt16:String]()
    var startScroll:NSPoint?
    var wheelTimer:Timer?
    var pointer=NSPoint.zero
    var landscape:Bool {rotation==1 || rotation==3}
    override var isFlipped:Bool {true}
    override var acceptsFirstResponder:Bool {true}
    override var mouseDownCanMoveWindow:Bool {false}
    override func acceptsFirstMouse(for event:NSEvent?)->Bool { true }
    override init(frame:NSRect) {
        super.init(frame:frame)
        activeDisplay=self
        wantsLayer=true
        layer?.backgroundColor=NSColor.black.cgColor
        layer?.contentsGravity = .resizeAspect
        layer?.minificationFilter = .linear
        layer?.magnificationFilter = .linear
        layer?.cornerRadius=13
        layer?.cornerCurve = .continuous
        layer?.masksToBounds=true
        registerForDraggedTypes([.fileURL])
        setAccessibilityElement(true)
        setAccessibilityRole(.group)
        setAccessibilityLabel("Android touchscreen")
        setAccessibilityHelp("Click to tap, drag to swipe, or hold Option while dragging to pinch.")
    }
    required init?(coder:NSCoder){fatalError()}
    func displayImage(_ image:CGImage,_ turn:Int32) {
        noteFrame()
        let changed=lastImage==nil || rotation != turn || lastImage?.width != image.width
        lastImage=image
        if rotation != turn {releaseAll()}
        rotation=turn
        if changed {frameChanged?()}
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        layer?.contents=image
        CATransaction.commit()
    }
    func location(_ event:NSEvent)->NSPoint {convert(event.locationInWindow,from:nil)}
    func touch(_ point:NSPoint,pressed:Bool) {
        pointer=point
        let u=min(max(point.x/max(bounds.width,1),0),1)
        let v=min(max(point.y/max(bounds.height,1),0),1)
        let a,b:CGFloat
        switch rotation {
        case 1:(a,b)=(1-v,u)
        case 2:(a,b)=(1-u,1-v)
        case 3:(a,b)=(v,1-u)
        default:(a,b)=(u,v)
        }
        let x=Int32((a*719).rounded()),y=Int32((b*1439).rounded()),multi=two
        touches.send(x, y, pressed:pressed, multi:multi)
    }
    override func mouseDown(with event:NSEvent) {
        guard ready else {return}
        window?.makeFirstResponder(self)
        endScroll()
        two=event.modifierFlags.contains(.option)
        down=true
        touch(location(event),pressed:true)
    }
    override func mouseDragged(with event:NSEvent) {
        if down { touch(location(event),pressed:true) }
    }
    override func mouseUp(with event:NSEvent) {
        if down {touch(location(event),pressed:false)}
        down=false
        two=false
    }
    override func rightMouseDown(with event:NSEvent) {
        if ready {key("GoBack")}
    }
    func endScroll() {
        wheelTimer?.invalidate()
        if startScroll != nil {touch(pointer,pressed:false);startScroll=nil}
    }
    override func scrollWheel(with event:NSEvent) {
        guard ready,!down else {return}
        if event.phase == .ended || event.phase == .cancelled {endScroll();return}
        if !event.momentumPhase.isEmpty {return}
        let multiplier:CGFloat=event.hasPreciseScrollingDeltas ? 1.0:11.0
        let dx=event.scrollingDeltaX*multiplier,dy=event.scrollingDeltaY*multiplier
        if dx==0 && dy==0 {return}
        if startScroll==nil {
            var p=location(event)
            p.y=max(0.22*bounds.height,min(0.78*bounds.height,p.y))
            p.x=max(0.12*bounds.width,min(0.88*bounds.width,p.x))
            startScroll=p
            touch(p,pressed:true)
        }
        let p=NSPoint(x:pointer.x+dx,y:pointer.y+dy)
        touch(p,pressed:true)
        if !bounds.insetBy(dx:8,dy:8).contains(p) {endScroll();return}
        wheelTimer?.invalidate()
        let idle=Timer(timeInterval:0.1,repeats:false){[weak self] _ in self?.endScroll()}
        wheelTimer=idle
        RunLoop.main.add(idle,forMode:.common)
    }
    override func keyDown(with event:NSEvent) {
        guard ready else {return}
        if event.modifierFlags.contains(.command) {super.keyDown(with:event);return}
        let special:[UInt16:String]=[36:"Enter",76:"Enter",48:"Tab",51:"Backspace",53:"GoBack",117:"Delete",123:"ArrowLeft",124:"ArrowRight",125:"ArrowDown",126:"ArrowUp",115:"Home",119:"End",116:"PageUp",121:"PageDown"]
        guard let s=special[event.keyCode] ?? event.characters, !s.isEmpty else {return}
        if special[event.keyCode]==nil && !s.utf8.allSatisfy({$0>=32 && $0<=126}) {
            if event.modifierFlags.contains(.control) {return}
            input.async { if BZSetClip(s)==1 {actions.async {adb(["shell","input","keyevent","279"])}} }
            return
        }
        if event.isARepeat {key(s);return}
        held[event.keyCode]=s
        key(s,0)
    }
    override func keyUp(with event:NSEvent) {
        if let s=held.removeValue(forKey:event.keyCode) {key(s,1)}
    }
    func releaseAll() {
        endScroll()
        if down {touch(pointer,pressed:false)}
        down=false
        two=false
        for name in held.values {key(name,1)}
        held.removeAll()
    }
    override func draggingEntered(_ sender:NSDraggingInfo)->NSDragOperation {
        if !ready {return []}
        layer?.borderColor=NSColor.systemCyan.cgColor
        layer?.borderWidth=3
        return .copy
    }
    override func draggingExited(_ sender:NSDraggingInfo?){ layer?.borderWidth=0 }
    override func performDragOperation(_ sender:NSDraggingInfo)->Bool {
        layer?.borderWidth=0
        guard ready, let urls=sender.draggingPasteboard.readObjects(forClasses:[NSURL.self],options:[.urlReadingFileURLsOnly:true]) as? [URL],!urls.isEmpty else {return false}
        dropped?(urls)
        return true
    }
}
