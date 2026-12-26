package com.toha.homecloud;

import android.content.Context;
import android.graphics.*;
import android.graphics.drawable.*;
import android.content.res.ColorStateList;
import android.view.*;
import android.widget.*;
import android.text.TextUtils;

/** Native, scalable visual vocabulary. No icon fonts or remote resources. */
final class CloudDesign {
 static final int BG=0xff0a1119, CARD=0xff0f1923, SURFACE=0xff152330, FIELD=0xff0b131c, EDGE=0xff344b5a;
 static final int WHITE=0xffedf4f5, MUTED=0xffbbcbd1, ICE=0xffa4d6e0, TINT=0xff183442;
 static final int SKY=0xff79b7d1, GOLD=0xffe8bc83, ALERT=0xffffc5a5;
 final Context c;
 CloudDesign(Context c){this.c=c;}
 int dp(float v){return Math.round(v*c.getResources().getDisplayMetrics().density);}
 GradientDrawable shape(int fill,int radius,int border){GradientDrawable g=new GradientDrawable();g.setColor(fill);g.setCornerRadius(dp(radius));if(border!=0)g.setStroke(dp(1),border);return g;}
 Drawable action(int fill,int radius,int border){return new RippleDrawable(ColorStateList.valueOf(0x3379b7d1),shape(fill,radius,border),shape(-1,radius,0));}
 TextView txt(String s,float size,int color,boolean bold){TextView v=new TextView(c);v.setText(s);v.setTextSize(size);v.setTextColor(color);v.setTypeface(Typeface.create(bold?"sans-serif-medium":"sans-serif",Typeface.NORMAL));if(bold&&size>=21)v.setLetterSpacing(-.025f);v.setIncludeFontPadding(false);v.setGravity(Gravity.CENTER_VERTICAL);return v;}
 void one(TextView t){t.setSingleLine(true);t.setEllipsize(TextUtils.TruncateAt.END);}
 LinearLayout col(){LinearLayout v=new LinearLayout(c);v.setOrientation(1);return v;}
 LinearLayout row(){LinearLayout v=new LinearLayout(c);v.setOrientation(0);v.setGravity(Gravity.CENTER_VERTICAL);return v;}
 void pad(View v,int l,int t,int r,int b){v.setPadding(dp(l),dp(t),dp(r),dp(b));}
 LinearLayout.LayoutParams lp(int w,int h){return new LinearLayout.LayoutParams(w<0?w:dp(w),h<0?h:dp(h));}
 LinearLayout.LayoutParams grow(){return new LinearLayout.LayoutParams(0,-2,1);}
 void gap(LinearLayout v,int n){View x=new View(c);v.addView(x,v.getOrientation()==1?lp(1,n):lp(n,1));}
 Icon icon(String key,int color){return new Icon(c,key,color);}
 LinearLayout button(String glyph,String title,boolean strong,Runnable click){LinearLayout b=row();b.setGravity(Gravity.CENTER);b.setBackground(action(strong?ICE:SURFACE,10,strong?0:EDGE));pad(b,8,2,8,2);int fg=strong?0xff0a1720:WHITE;b.addView(icon(glyph,fg),lp(21,21));gap(b,7);TextView t=txt(title,15,fg,true);one(t);b.addView(t);b.setOnClickListener(v->click.run());b.setFocusable(true);b.setContentDescription(title);return b;}
 View tool(String glyph,String label,Runnable click){FrameLayout f=new FrameLayout(c);f.setBackground(action(SURFACE,10,EDGE));f.addView(icon(glyph,WHITE),new FrameLayout.LayoutParams(dp(20),dp(20),Gravity.CENTER));f.setFocusable(true);f.setOnClickListener(v->click.run());f.setContentDescription(label);return f;}
 static final class Icon extends View {
   String kind; int color; Paint p=new Paint(1); Canvas canvas;
   Icon(Context c,String k,int x){super(c);kind=k;color=x;setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);}
   void line(float... xy){Path a=new Path();a.moveTo(xy[0],xy[1]);for(int i=2;i<xy.length;i+=2)a.lineTo(xy[i],xy[i+1]);canvas.drawPath(a,p);}
   void rounded(float a,float b,float c,float d,float r){canvas.drawRoundRect(a,b,c,d,r,r,p);}
   @Override protected void onDraw(Canvas c){canvas=c;float size=Math.min(getWidth(),getHeight());c.save();c.translate((getWidth()-size)/2,(getHeight()-size)/2);c.scale(size/24,size/24);p.setStyle(Paint.Style.STROKE);p.setStrokeWidth(1.7f);p.setStrokeCap(Paint.Cap.ROUND);p.setStrokeJoin(Paint.Join.ROUND);p.setColor(color);
     switch(kind){
       case "cloud": { Path s=new Path();s.moveTo(6,18);s.cubicTo(.5f,18,.5f,10,6,9.3f);s.cubicTo(7,2,17.1f,2.4f,18.3f,9);s.cubicTo(24.5f,9.2f,24,18,18.3f,18);s.close();c.drawPath(s,p);break;}
       case "scan":line(9,3,3,3,3,9);line(15,3,21,3,21,9);line(21,15,21,21,15,21);line(9,21,3,21,3,15);rounded(7,7,10,10,.5f);rounded(14,7,17,10,.5f);rounded(7,14,10,17,.5f);line(14,15,17,15,17,18);break;
       case "link":c.drawArc(2,10,14,21,20,255,false,p);c.drawArc(10,3,22,14,200,255,false,p);line(8,16,16,8);break;
       case "folder":line(2.5f,18,2.5f,5.5f,9,5.5f,11.4f,8,21,8,21,18,2.5f,18);break;
       case "new":line(3,18,3,5,9,5,12,8,21,8,21,12);line(3,18,12,18);line(17,14,17,21);line(13.5f,17.5f,20.5f,17.5f);break;
       case "download":line(12,3,12,16);line(7,11,12,16,17,11);line(3,16,3,21,21,21,21,16);break;
       case "upload":line(12,16,12,3);line(7,8,12,3,17,8);line(3,16,3,21,21,21,21,16);break;
       case "refresh": c.drawArc(4,4,20,20,0,292,false,p);line(20,3,20,9,14,9);break;
       case "sort":line(3,6,21,6);line(3,12,16,12);line(3,18,10,18);break;
       case "back":line(15,5,8,12,15,19);break;
       case "next":line(9,5,16,12,9,19);break;
       case "more":for(int i=5;i<=19;i+=7)c.drawCircle(12,i,1.1f,p);break;
       case "wifi":c.drawArc(0,6,24,25,218,104,false,p);c.drawArc(5,11,19,21,215,110,false,p);c.drawCircle(12,18,1,p);break;
       case "photo":rounded(3,4,21,20,2);line(3,17,8,12,12,16,16,10,21,16);c.drawCircle(9,9,1,p);break;
       case "film":rounded(3,5,21,19,2);line(10,9,15,12,10,15,10,9);break;
       case "audio":line(10,17,10,6,19,4,19,15);c.drawOval(5,15,10,20,p);c.drawOval(14,13,19,18,p);break;
       case "find":c.drawCircle(10,10,6,p);line(15,15,21,21);break;
       case "clock":c.drawCircle(12,12,9,p);line(12,7,12,12,16,14);break;
       default:line(5,21,5,3,14,3,19,8,19,21,5,21);line(14,3,14,8,19,8);line(8,13,16,13);line(8,16,13,16);
     }c.restore();canvas=null;
   }
 }
}
