package dev.blueitz.inspector;

import android.accessibilityservice.AccessibilityServiceInfo;
import android.app.*;
import android.graphics.*;
import android.hardware.display.DisplayManager;
import android.net.*;
import android.os.Bundle;
import android.os.SystemClock;
import android.system.*;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.TimeoutException;
import org.json.*;

public final class Reader extends Instrumentation {
    private String name;
    private UiAutomation ui;
    private int budget;
    private boolean truncated;
    private Rect display = new Rect();

    @Override public void onCreate(Bundle args) {
        super.onCreate(args);
        name = args.getString("socket","");
        start();
    }
    private static void text(JSONObject row,String field,CharSequence value) throws JSONException {
        if(value!=null && value.length()>0) row.put(field,value.toString());
    }
    private void visit(AccessibilityNodeInfo node,int depth,JSONArray rows) throws JSONException {
        if(node==null || node.isPassword()) return;
        if(--budget<0 || depth>70){truncated=true;return;}
        Rect box=new Rect();
        node.getBoundsInScreen(box);
        if(node.isVisibleToUser() && box.intersect(display)) {
            JSONObject o=new JSONObject();
            text(o,"id",node.getViewIdResourceName());
            text(o,"text",node.getText());
            text(o,"hint",node.getHintText());
            text(o,"description",node.getContentDescription());
            if(node.isClickable()) o.put("clickable",true);
            if(node.isFocused()) o.put("focused",true);
            if(node.isScrollable()) o.put("scrollable",true);
            if(o.length()!=0) {
                if(!node.isEnabled()) o.put("disabled",true);
                if(node.isSelected()) o.put("selected",true);
                if(node.isChecked()) o.put("checked",true);
                String type=String.valueOf(node.getClassName());
                o.put("class",type.substring(type.lastIndexOf('.')+1));
                text(o,"package",node.getPackageName());
                o.put("bounds",new JSONArray(new int[]{box.left,box.top,box.right,box.bottom}));
                o.put("center",new JSONArray(new int[]{box.centerX(),box.centerY()}));
                rows.put(o);
            }
        }
        for(int i=0,n=node.getChildCount();i<n;i++){
            if(budget<=0){truncated=true;break;}
            visit(node.getChild(i),depth+1,rows);
        }
    }
    private void prepare() throws Exception {
        if(ui==null) {
            ui=getUiAutomation(UiAutomation.FLAG_DONT_SUPPRESS_ACCESSIBILITY_SERVICES);
            AccessibilityServiceInfo info=ui.getServiceInfo();
            info.flags |= AccessibilityServiceInfo.FLAG_REPORT_VIEW_IDS | AccessibilityServiceInfo.FLAG_INCLUDE_NOT_IMPORTANT_VIEWS;
            ui.setServiceInfo(info);
        }
        try{ui.waitForIdle(55,270);}catch(TimeoutException busy){}
    }
    private void preview(OutputStream stream) throws IOException {
        Bitmap full=ui.takeScreenshot();
        if(full==null) return;
        int w=full.getWidth(),h=full.getHeight();
        int scale=Math.max(1,(Math.max(w,h)+719)/720);
        Bitmap small=Bitmap.createScaledBitmap(full,Math.max(1,w/scale),Math.max(1,h/scale),true);
        if(small!=full)full.recycle();
        try {
            DataOutputStream output=new DataOutputStream(stream);
            output.writeInt(w);
            output.writeInt(h);
            small.compress(Bitmap.CompressFormat.PNG,100,output);
            output.flush();
        } finally {small.recycle();}
    }
    private JSONObject tree() throws Exception {
        ui.clearCache();
        AccessibilityNodeInfo root=ui.getRootInActiveWindow();
        if(root==null) return new JSONObject().put("retry",true);
        android.view.Display screen=getContext().getSystemService(DisplayManager.class).getDisplay(0);
        Point size=new Point();
        screen.getRealSize(size);
        display.set(0,0,size.x,size.y);
        int rotation=screen.getRotation();
        budget=2500;
        truncated=false;
        JSONArray rows=new JSONArray();
        visit(root,0,rows);
        JSONObject result=new JSONObject().put("rotation",rotation).put("nodes",rows);
        if(truncated) result.put("truncated",true);
        return result;
    }
    @Override public void onStart() {
        Bundle result=new Bundle();
        try {
            if(!name.matches("blueitz_[a-f0-9]{32}"))throw new IllegalArgumentException();
            try(LocalServerSocket server=new LocalServerSocket(name)) {
                StructPollfd fd=new StructPollfd();
                fd.fd=server.getFileDescriptor();fd.events=(short)OsConstants.POLLIN;
                long deadline=SystemClock.elapsedRealtime()+15000;
                while(true) {
                    long left=deadline-SystemClock.elapsedRealtime();
                    if(left<=0 || Os.poll(new StructPollfd[]{fd},(int)left)<=0)break;
                    try(LocalSocket s=server.accept()){
                        if(s.getPeerCredentials().getUid()!=2000) continue;
                        s.setSoTimeout(1200);
                        int command=s.getInputStream().read();
                        if(command=='q'){s.getOutputStream().write('!');break;}
                        if(command!='u' && command!='p')continue;
                        prepare();
                        if(command=='p')preview(s.getOutputStream());
                        else s.getOutputStream().write(tree().toString().getBytes(StandardCharsets.UTF_8));
                        deadline=SystemClock.elapsedRealtime()+15000;
                    } catch(IOException disconnected){}
                }
            }
        } catch(Exception e){result.putString("error",e.toString());}
        finish(result.containsKey("error")?Activity.RESULT_CANCELED:Activity.RESULT_OK,result);
    }
}
