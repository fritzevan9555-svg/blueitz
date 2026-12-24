import AppKit

extension NSColor {
    static let slate=NSColor(srgbRed:0.070,green:0.085,blue:0.121,alpha:1)
    static let ice=NSColor(srgbRed:0.48,green:0.79,blue:1,alpha:1)
}
func symbol(_ name:String,_ size:CGFloat=16)->NSImage? {
    NSImage(systemSymbolName:name,accessibilityDescription:nil)?.withSymbolConfiguration(.init(pointSize:size,weight:.medium))
}

final class Tool:NSButton {
    var run:(()->Void)?
    var tracking:NSTrackingArea?
    init(_ icon:String,_ hint:String,_ size:CGFloat=16,_ block:@escaping ()->Void) {
        super.init(frame:.zero)
        run=block
        target=self
        action=#selector(tapped)
        image=symbol(icon,size)
        imagePosition = .imageOnly
        title=""
        isBordered=false
        wantsLayer=true
        layer?.cornerRadius=9
        layer?.cornerCurve = .continuous
        contentTintColor = .init(white:0.92,alpha:1)
        setButtonType(.momentaryChange)
        setAccessibilityLabel(hint)
        toolTip=hint
        focusRingType = .exterior
    }
    required init?(coder:NSCoder){fatalError()}
    @objc func tapped(){run?()}
    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let area=tracking {removeTrackingArea(area)}
        let a=NSTrackingArea(rect:.zero,options:[.mouseEnteredAndExited,.activeInKeyWindow,.inVisibleRect],owner:self,userInfo:nil)
        addTrackingArea(a)
        tracking=a
    }
    override func mouseEntered(with event:NSEvent) {if isEnabled {layer?.backgroundColor=NSColor.white.withAlphaComponent(0.105).cgColor}}
    override func mouseExited(with event:NSEvent) {layer?.backgroundColor=NSColor.clear.cgColor}
}

func label(_ title:String,_ size:CGFloat,_ weight:NSFont.Weight = .regular,_ color:NSColor = .white)->NSTextField {
    let v=NSTextField(labelWithString:title)
    v.alignment = .center
    v.font = .systemFont(ofSize:size,weight:weight)
    v.textColor=color
    return v
}

final class Shell:NSView {
    let phone=PhoneDisplay(frame:.zero)
    let title=label("Blueitz",13,.semibold)
    let dot=NSView()
    let divider=NSView()
    let splash=NSView()
    let mark=NSImageView()
    let name=label("Blueitz",26,.bold)
    let stage=label("",13,.medium,NSColor(white:0.8,alpha:1))
    let spin=NSProgressIndicator()
    let toast=label("",13,.medium)
    let retry=NSButton(title:"Try Again",target:nil,action:nil)
    let reveal=NSButton(title:"Show Log",target:nil,action:nil)
    var buttons=[Tool]()
    var pin:Tool!
    var more:Tool!
    var error=false
    var toastHide:DispatchWorkItem?
    var pinned=false {didSet {
        pin.image=symbol(pinned ? "pin.fill":"pin",13)
        pin.contentTintColor=pinned ? .ice:NSColor(white:0.85,alpha:1)
        window?.level=pinned ? .floating:.normal
    }}
    override var isFlipped:Bool {true}
    override var mouseDownCanMoveWindow:Bool {true}
    func setup(_ app:Blueitz) {
        wantsLayer=true
        layer?.backgroundColor=NSColor.slate.cgColor
        addSubview(title)
        addSubview(dot)
        dot.wantsLayer=true
        dot.layer?.cornerRadius=3
        dot.layer?.backgroundColor=NSColor.ice.cgColor
        addSubview(phone)
        phone.isHidden=true
        pin=Tool("pin","Keep on Top",13){ [weak app] in app?.togglePin() }
        more=Tool("ellipsis.circle","Phone Controls",15){[weak app] in app?.controls()}
        addSubview(pin)
        addSubview(more)
        divider.wantsLayer=true
        divider.layer?.backgroundColor=NSColor.white.withAlphaComponent(0.18).cgColor
        addSubview(divider)
        buttons=[
            Tool("chevron.left","Back  (Esc)",17){ key("GoBack") },
            Tool("circle","Home  (⌘1)",16){ key("GoHome") },
            Tool("rectangle.on.rectangle","Recent Apps  (⌘2)",15){key("AppSwitch")},
            Tool("rotate.right","Rotate  (⌘R)",16){[weak app] in app?.rotate()},
            Tool("camera","Save Screenshot  (⇧⌘S)",16){[weak app] in app?.saveScreenshot()},
            Tool("plus.app","Install APK  (⌘O)",17){[weak app] in app?.chooseAPK()}
        ]
        for b in buttons {addSubview(b);b.isEnabled=false}
        buttons.last?.contentTintColor = .ice
        addSubview(splash)
        splash.wantsLayer=true
        splash.layer?.cornerRadius=13
        splash.layer?.cornerCurve = .continuous
        let bg=CAGradientLayer()
        bg.colors=[NSColor(srgbRed:0.067,green:0.142,blue:0.285,alpha:1).cgColor,NSColor(srgbRed:0.04,green:0.061,blue:0.109,alpha:1).cgColor]
        bg.startPoint=CGPoint(x:0.15,y:1)
        bg.endPoint=CGPoint(x:0.75,y:0.12)
        splash.layer?.addSublayer(bg)
        splash.layer?.masksToBounds=true
        mark.image=NSApp.applicationIconImage
        mark.imageScaling = .scaleProportionallyUpOrDown
        spin.style = .spinning
        spin.controlSize = .small
        stage.maximumNumberOfLines=5
        stage.lineBreakMode = .byWordWrapping
        stage.cell?.wraps=true
        for v in [mark,name,stage,spin,retry,reveal] as [NSView] {splash.addSubview(v)}
        retry.target=app
        retry.action=#selector(Blueitz.retry)
        reveal.target=app
        reveal.action=#selector(Blueitz.showLog)
        spin.startAnimation(nil)
        addSubview(toast)
        toast.isHidden=true
        toast.wantsLayer=true
        toast.layer?.backgroundColor=NSColor(white:0.08,alpha:0.96).cgColor
        toast.layer?.cornerRadius=12
        toast.layer?.masksToBounds=true
        toast.lineBreakMode = .byTruncatingTail
        loading("Starting Android")
    }

    func loading(_ text:String,failure:Bool=false) {
        error=failure
        stage.stringValue=text
        name.stringValue=failure ? "Couldn’t open phone":"Blueitz"
        name.font = .systemFont(ofSize:failure ? 19:26,weight:.bold)
        splash.isHidden=false
        phone.isHidden=true
        phone.ready=false
        dot.layer?.backgroundColor=(failure ? NSColor.systemOrange:NSColor.ice).cgColor
        spin.isHidden=failure
        if !failure {spin.startAnimation(nil)}
        retry.isHidden = !failure
        reveal.isHidden = !failure
        buttons.forEach{$0.isEnabled=false}
        more.isEnabled=false
        needsLayout=true
    }
    func showPhone() {
        spin.stopAnimation(nil)
        splash.isHidden=true
        phone.isHidden=false
        phone.ready=true
        dot.layer?.backgroundColor=NSColor(srgbRed:0.22,green:0.89,blue:0.65,alpha:1).cgColor
        buttons.forEach{$0.isEnabled=true}
        more.isEnabled=true
        window?.makeFirstResponder(phone)
        needsLayout=true
    }
    func message(_ text:String,seconds:Double=2.4) {
        toastHide?.cancel()
        toast.stringValue=text
        toast.isHidden=false
        needsLayout=true
        let hide=DispatchWorkItem { [weak self] in self?.toast.isHidden=true }
        toastHide=hide
        DispatchQueue.main.asyncAfter(deadline:.now()+seconds,execute:hide)
    }
    override func layout() {
        super.layout()
        guard pin != nil else {return}
        let w=bounds.width,h=bounds.height
        let top:CGFloat=34,bottom:CGFloat=50
        let area=NSRect(x:8,y:top,width:w-16,height:h-top-bottom)
        let ratio:CGFloat=phone.landscape ? 2:0.5
        let fitW=floor(min(area.width,area.height*ratio))
        let fitH=floor(fitW/ratio)
        phone.frame=NSRect(x:floor(area.midX-fitW/2),y:floor(area.midY-fitH/2),width:fitW,height:fitH)
        title.frame=NSRect(x:w/2-45,y:8,width:90,height:19)
        dot.frame=NSRect(x:w/2-35,y:14,width:6,height:6)
        pin.frame=NSRect(x:w-73,y:2,width:31,height:29)
        more.frame=NSRect(x:w-40,y:2,width:32,height:29)
        let pitch=min(56,floor((w-31)/6))
        for (i,b) in buttons.enumerated() {
            let x=w/2+CGFloat(i-3)*pitch+(i<3 ? -6:6)
            b.frame=NSRect(x:x+2,y:h-44,width:pitch-4,height:38)
        }
        divider.frame=NSRect(x:floor(w/2),y:h-34,width:1,height:18)
        splash.frame=area
        CATransaction.begin();CATransaction.setDisableActions(true)
        splash.layer?.sublayers?.first?.frame=splash.bounds
        CATransaction.commit()
        let cx=area.width/2,cy=area.height/2
        mark.frame=NSRect(x:cx-53,y:cy+(error ? 34:7),width:106,height:106)
        name.frame=NSRect(x:0,y:cy-(error ? 6:33),width:area.width,height:34)
        let noteWidth=min(340,area.width-32)
        stage.frame=NSRect(x:cx-noteWidth/2,y:cy-(error ? 105:63),width:noteWidth,height:error ? 92:21)
        spin.frame=NSRect(x:cx-8,y:cy-101,width:16,height:16)
        retry.frame=NSRect(x:cx+3,y:cy-135,width:100,height:32)
        reveal.frame=NSRect(x:cx-103,y:cy-135,width:100,height:32)
        let tw=min(area.width-24,toast.intrinsicContentSize.width+38)
        toast.frame=NSRect(x:floor(w/2-tw/2),y:area.maxY-63,width:tw,height:34)
        toast.cell?.usesSingleLineMode=true
    }
}
