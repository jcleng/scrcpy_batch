package ui

import (
 "image"
 "math"

 "fyne.io/fyne/v2"
 "fyne.io/fyne/v2/canvas"
 "fyne.io/fyne/v2/driver/desktop"
 "fyne.io/fyne/v2/widget"
 "scrcpy_batch/internal/scrcpy"
)

// Match ImageFillContain, excluding the bars around the actual video.
func normalize(p fyne.Position,size fyne.Size,w,h int)(float64,float64,bool){
 if w<=0||h<=0||size.Width<=0||size.Height<=0{return 0,0,false}
 scale:=math.Min(float64(size.Width)/float64(w),float64(size.Height)/float64(h))
 x:=.5+float64(p.X-size.Width/2)/(float64(w)*scale)
 y:=.5+float64(p.Y-size.Height/2)/(float64(h)*scale)
 return max(0,min(1,x)),max(0,min(1,y)),x>=0&&x<=1&&y>=0&&y<=1
}

type target struct {send func([]byte)bool;w,h int}
type targets []target
func (ts targets) touch(action byte,x,y float64){for _,t:=range ts{t.send(scrcpy.Touch(action,x,y,t.w,t.h))}}
func (ts targets) broadcast(b []byte){for _,t:=range ts{t.send(b)}}

type screen struct{
 widget.BaseWidget
 view *canvas.Image
 canvas fyne.Canvas
 selectTargets func()targets
 toggle func()
 gesture targets
 x,y float64
}

func newScreen(c fyne.Canvas,targetsFor func()targets,toggle func())*screen{
 s:=&screen{view:canvas.NewImageFromImage(nil),canvas:c,selectTargets:targetsFor,toggle:toggle}
 s.view.FillMode=canvas.ImageFillContain;s.ExtendBaseWidget(s);return s
}
func(s *screen)CreateRenderer()fyne.WidgetRenderer{return widget.NewSimpleRenderer(s.view)}
func(s *screen)set(im *image.RGBA){
 if im==nil{s.release();s.view.Image=nil}else{s.view.Image=im};s.view.Refresh()
}
func(s *screen)coords(p fyne.Position)(float64,float64,bool){
 if s.view.Image==nil{return 0,0,false};b:=s.view.Image.Bounds();return normalize(p,s.Size(),b.Dx(),b.Dy())
}
func(s *screen)MouseDown(e *desktop.MouseEvent){
 if e.Modifier&fyne.KeyModifierControl!=0{s.toggle();return}
 x,y,ok:=s.coords(e.Position);if !ok{return};s.canvas.Focus(s)
 ts:=s.selectTargets()
 switch e.Button{
 case desktop.MouseButtonSecondary:ts.broadcast(scrcpy.Key(4))
 case desktop.MouseButtonTertiary:ts.broadcast(scrcpy.Key(3))
 case desktop.MouseButtonPrimary:
  s.release();s.x,s.y=x,y;s.gesture=ts;s.gesture.touch(scrcpy.Down,x,y)
 }
}
func(s *screen)MouseUp(e *desktop.MouseEvent){if e.Button==desktop.MouseButtonPrimary{s.x,s.y,_=s.coords(e.Position);s.release()}}
func(s *screen)Dragged(e *fyne.DragEvent){
 if len(s.gesture)==0{return}
 s.x,s.y,_=s.coords(e.Position);s.gesture.touch(scrcpy.Move,s.x,s.y)
}
func(s *screen)release(){s.gesture.touch(scrcpy.Up,s.x,s.y);s.gesture=nil}
func(s *screen)DragEnd(){s.release()}
func(s *screen)FocusLost(){s.release()}
func(s *screen)FocusGained(){}
func(s *screen)Scrolled(e *fyne.ScrollEvent){
 x,y,ok:=s.coords(e.Position);if !ok{return}
 for _,t:=range s.selectTargets(){t.send(scrcpy.Scroll(x,y,float64(e.Scrolled.DX)/10,float64(e.Scrolled.DY)/10,t.w,t.h))}
}
func(s *screen)TypedRune(r rune){if r>=32&&r<127{s.selectTargets().broadcast(scrcpy.Text(string(r)))}}
func(s *screen)TypedKey(e *fyne.KeyEvent){
 code:=map[fyne.KeyName]uint32{fyne.KeyReturn:66,fyne.KeyEnter:66,fyne.KeyBackspace:67,fyne.KeyEscape:4,fyne.KeyUp:19,fyne.KeyDown:20,fyne.KeyLeft:21,fyne.KeyRight:22,fyne.KeyDelete:112}[e.Name]
 if code!=0{s.selectTargets().broadcast(scrcpy.Key(code))}
}
