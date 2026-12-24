import AppKit

func rgb(_ code:Int,_ a:Double=1.0)->CGColor {
    CGColor(srgbRed:Double((code>>16)&255)/255,green:Double((code>>8)&255)/255,blue:Double(code&255)/255,alpha:a)
}
func P(_ x:CGFloat,_ y:CGFloat)->CGPoint { .init(x:x,y:y) }
let dir=URL(fileURLWithPath:CommandLine.arguments[1])
for side in [16,32,128,256,512] {
    for scale in [1,2] {
        let n=side*scale, f=CGFloat(n)/1024
        let space=CGColorSpace(name:CGColorSpace.sRGB)!
        let c=CGContext(data:nil,width:n,height:n,bitsPerComponent:8,bytesPerRow:4*n,space:space,bitmapInfo:CGImageAlphaInfo.premultipliedLast.rawValue)!
        c.translateBy(x:0,y:CGFloat(n)); c.scaleBy(x:f,y:-f)
        func gradient(_ colors:[CGColor],_ a:CGPoint,_ b:CGPoint) {
            c.drawLinearGradient(CGGradient(colorsSpace:space,colors:colors as CFArray,locations:nil)!,start:a,end:b,options:[.drawsBeforeStartLocation,.drawsAfterEndLocation])
        }
        func glow(_ at:CGPoint,_ col:CGColor,_ radius:CGFloat) {
            c.drawRadialGradient(CGGradient(colorsSpace:space,colors:[col,col.copy(alpha:0)!] as CFArray,locations:nil)!,startCenter:at,startRadius:1,endCenter:at,endRadius:radius,options:[])
        }
        let tile=CGMutablePath()
        tile.move(to:P(512,100)); tile.addLine(to:P(619,100))
        tile.addCurve(to:P(924,405),control1:P(854,100),control2:P(924,170))
        tile.addLine(to:P(924,619)); tile.addCurve(to:P(619,924),control1:P(924,854),control2:P(854,924))
        tile.addLine(to:P(405,924)); tile.addCurve(to:P(100,619),control1:P(170,924),control2:P(100,854))
        tile.addLine(to:P(100,405)); tile.addCurve(to:P(405,100),control1:P(100,170),control2:P(170,100)); tile.closeSubpath()
        c.saveGState()
        c.setShadow(offset:CGSize(width:0,height:-14*f),blur:24*f,color:rgb(0x020a31,0.32))
        c.addPath(tile);c.setFillColor(rgb(0x102be5));c.fillPath(); c.restoreGState()
        c.addPath(tile);c.clip()
        gradient([rgb(0x258dff),rgb(0x155bff),rgb(0x1833e3),rgb(0x2b16a6)],P(285,100),P(774,937))
        glow(P(225,91),rgb(0x53f6ff,0.95),602)
        glow(P(929,809),rgb(0x9968ff,0.68),437)
        let curve=CGMutablePath(); curve.move(to:P(40,753));curve.addCurve(to:P(954,171),control1:P(328,386),control2:P(624,686));curve.addLine(to:P(948,991));curve.addLine(to:P(47,990));curve.closeSubpath()
        c.saveGState();c.addPath(curve); c.clip()
        gradient([rgb(0x0428e9,0.54),rgb(0x05148a,0.03)],P(247,535),P(717,835)); c.restoreGState()
        c.setLineWidth(8); c.addPath(tile); c.setStrokeColor(rgb(0xc4fcff,0.33)); c.strokePath()
        let b=CGMutablePath()
        b.move(to:P(289,329));b.addCurve(to:P(364,254),control1:P(289,279),control2:P(313,254))
        b.addLine(to:P(553,254));b.addCurve(to:P(718,390),control1:P(652,254),control2:P(718,300))
        b.addCurve(to:P(654,497),control1:P(718,438),control2:P(695,474))
        b.addCurve(to:P(750,619),control1:P(716,514),control2:P(750,561))
        b.addCurve(to:P(565,770),control1:P(750,713),control2:P(675,770))
        b.addLine(to:P(363,770));b.addCurve(to:P(289,696),control1:P(313,770),control2:P(289,746));b.closeSubpath()
        b.move(to:P(437,354));b.addLine(to:P(537,354));b.addCurve(to:P(590,400),control1:P(571,354),control2:P(590,369))
        b.addCurve(to:P(537,448),control1:P(590,431),control2:P(568,448))
        b.addLine(to:P(437,448));b.addCurve(to:P(416,427),control1:P(424,448),control2:P(416,439))
        b.addLine(to:P(416,375));b.addCurve(to:P(437,354),control1:P(416,362),control2:P(424,354));b.closeSubpath()
        b.move(to:P(434,548)); b.addCurve(to:P(472,525),control1:P(434,526),control2:P(452,515))
        b.addLine(to:P(601,589)); b.addCurve(to:P(601,632),control1:P(624,600),control2:P(624,621))
        b.addLine(to:P(472,697));b.addCurve(to:P(434,675),control1:P(452,708),control2:P(434,698)); b.closeSubpath()
        c.saveGState()
        c.setShadow(offset:CGSize(width:0,height:-22*f),blur:32*f,color:rgb(0x02144f,0.48))
        c.translateBy(x:0,y:10);c.addPath(b); c.setFillColor(rgb(0x86daff)); c.fillPath(using:.evenOdd)
        c.restoreGState()
        c.addPath(b); c.clip(using:.evenOdd)
        gradient([rgb(0xffffff),rgb(0xf3ffff),rgb(0xbdf3ff)],P(557,401),P(695,812))
        let name="icon_\(side)x\(side)"+(scale==2 ? "@2x":"")+".png"
        try! NSBitmapImageRep(cgImage:c.makeImage()!).representation(using:.png,properties:[:])!.write(to:dir.appendingPathComponent(name))
    }
}
