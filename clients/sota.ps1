if ($root.Current.ClassName -ne 'FLUTTER_RUNNER_WIN32_WINDOW' -or $secret -notmatch '^[a-fA-F0-9-]{36}$') {return 'no-window'}
Add-Type -AssemblyName System.Drawing
Add-Type -ReferencedAssemblies System.Drawing -TypeDefinition @'
using System;
using System.Drawing;
using System.Runtime.InteropServices;
public static class SotaForm {
 [StructLayout(LayoutKind.Sequential)] public struct Rect { public int left,top,right,bottom; }
 [DllImport("user32.dll")] static extern bool GetClientRect(IntPtr h,out Rect r);
 [DllImport("user32.dll")] static extern bool PrintWindow(IntPtr h,IntPtr dc,int flags);
 [DllImport("user32.dll")] static extern IntPtr GetParent(IntPtr h);
 [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h,out uint id);
 [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern IntPtr SendMessageTimeout(IntPtr h,int m,IntPtr w,IntPtr l,uint flags,uint millis,out IntPtr result);
 public static bool Owner(IntPtr parent,IntPtr view,int id) {
  uint p;return view!=IntPtr.Zero && GetParent(view)==parent && GetWindowThreadProcessId(view,out p)!=0 && p==id;
 }
 static bool Send(IntPtr h,int m,int w,int l){
  IntPtr r;return SendMessageTimeout(h,m,(IntPtr)w,(IntPtr)l,2,1500,out r)!=IntPtr.Zero;
 }
 public static bool Click(IntPtr h,int x,int y){
  int point=x+(y<<16);return Send(h,512,0,point)&&Send(h,513,1,point)&&Send(h,514,0,point);
 }
 public static bool Fill(IntPtr parent,IntPtr view,int id,string text){
  foreach(char c in text)if(!Owner(parent,view,id)||!Send(view,258,c,1))return false;
  return true;
 }
 static bool Grey(Color c) { return c.R>=42 && c.R<=76 && Math.Abs(c.R-c.B)<6 && Math.Abs(c.G-c.B)<6; }
 static bool Gold(Color c) {return c.R>195 && c.G>165 && c.B<105;}
 static int Middle(Bitmap b,int from,int to,bool gold) {
  int best=0,center=-1,n=0,w=b.Width;
  for(int y=from;y<to;y++){
   Color a=b.GetPixel(w*8/100,y),c=b.GetPixel(w*82/100,y);
   if(gold?Gold(a)&&Gold(c):Grey(a)&&Grey(c)){
    n++; if(n>best){best=n;center=y-n/2;}
   } else {n=0;}
  }
  return best>w/18?center:-1;
 }
 public static int[] Inspect(IntPtr parent) {
  Rect r;
  if(!GetClientRect(parent,out r)||r.right<190||r.right>2400||r.bottom<290||r.bottom>3600)return null;
  int w=r.right,h=r.bottom;
  using(Bitmap b=new Bitmap(w,h)){
   using(Graphics g=Graphics.FromImage(b)){
    IntPtr dc=g.GetHdc();bool ok=PrintWindow(parent,dc,3);g.ReleaseHdc(dc);if(!ok)return null;
   }
   // Require the login field, the yellow submit bar and the lower grey sign-in bar.
   // Nothing is sent on a dashboard or a different dialog. Use the actual client pixels.
   int field=Middle(b,h*34/100,h*66/100,false);
   int button=Middle(b,h*72/100,h*93/100,true);
   int other=Middle(b,h*90/100,h,false);
   if(field<0||button<0||other<=button||b.GetPixel(w/2,h/15).R>55)return null;
   int dots=0;
   for(int y=field-w/28;y<=field+w/28;y++){
    bool was=false;int count=0;
    for(int x=w*7/100;x<w*83/100;x++){
     var c=b.GetPixel(x,y);bool white=c.R>165&&c.B>165&&c.G>165;
     if(white&&!was)count++;was=white;
    }
    dots=Math.Max(dots,count);
   }
   return new int[]{w,field,button,dots};
  }
 }
}
'@
function OwnView {
 return (SameWindow) -and [SotaForm]::Owner($h,$view,$p.Id)
}
for ($i=0;$i -lt 36;$i++) {
 Start-Sleep -Milliseconds 400
 $child=$root.FindFirst([Windows.Automation.TreeScope]::Children,[Windows.Automation.Condition]::TrueCondition)
 if (!$child -or $child.Current.ClassName -ne 'FLUTTERVIEW') {continue}
 $view=[IntPtr]$child.Current.NativeWindowHandle
 if (!(OwnView)) {return 'no-window'}
 $layout=[SotaForm]::Inspect($h)
 if ($layout) {break}
}
if (!$layout) {return 'no-login-form'}
if ($layout[3] -ge 30) {return 'existing-input'}
if (!(OwnView) -or ![SotaForm]::Click($view,[int]($layout[0]/3),$layout[1])) {return 'no-focus'}
Start-Sleep -Milliseconds 500
if (!(OwnView) -or ![SotaForm]::Inspect($h) -or ![SotaForm]::Fill($h,$view,$p.Id,$secret)) {return 'not-filled'}
Start-Sleep -Milliseconds 900
$after=[SotaForm]::Inspect($h)
if (!$after -or $after[3] -lt 30 -or $after[3] -gt 38 -or !(OwnView)) {return 'check-input'}
