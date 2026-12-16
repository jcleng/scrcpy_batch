package ui

import (
 "context"
 "fmt"
 "image/color"
 "strings"
 "sync"
 "sync/atomic"
 "time"

 "fyne.io/fyne/v2"
 "fyne.io/fyne/v2/canvas"
 "fyne.io/fyne/v2/container"
 "fyne.io/fyne/v2/layout"
 "fyne.io/fyne/v2/theme"
 "fyne.io/fyne/v2/widget"
 "scrcpy_batch/internal/adb"
 "scrcpy_batch/internal/scrcpy"
)

var (
 accent=color.NRGBA{65,214,188,255}
 panel=color.NRGBA{29,39,54,255}
 background=color.NRGBA{15,22,33,255}
 muted=color.NRGBA{165,181,200,255}
)

type dark struct{fyne.Theme}
func(d dark)Color(n fyne.ThemeColorName,v fyne.ThemeVariant)color.Color{
 switch n{
 case theme.ColorNameBackground,theme.ColorNameForegroundOnPrimary:return background
 case theme.ColorNameButton:return color.NRGBA{45,59,78,255}
 case theme.ColorNamePrimary,theme.ColorNameSuccess:return accent
 case theme.ColorNameFocus:return color.NRGBA{65,214,188,70}
 case theme.ColorNameHeaderBackground:return panel
 };return d.Theme.Color(n,theme.VariantDark)
}

func pad(x,y float32,o fyne.CanvasObject)*fyne.Container{return container.New(layout.NewCustomPaddedLayout(y,y,x,x),o)}
func label(s string)*widget.Label{l:=widget.NewLabel(s);l.Truncation=fyne.TextTruncateEllipsis;return l}

type tile struct{
 info adb.Device
 check *widget.Check
 box *canvas.Rectangle
 root fyne.CanvasObject
 state *widget.Label
 screen *screen
 note *widget.Label
 retry *widget.Button
 session *scrcpy.Session
 cancel context.CancelFunc
}

// All widget and selection state is confined to the Fyne event thread.
type window struct{
 fyne.Window
 ctx context.Context
 workers sync.WaitGroup
 adb adb.Client
 server string
 options scrcpy.Options
 tiles []*tile
 grid *fyne.Container
 empty,counts,summary,logText *widget.Label
 logs *container.Scroll
 lines []string
 monitor context.CancelFunc
 busy bool
}

func Run(app fyne.App,jar string){
 app.Settings().SetTheme(dark{theme.DefaultTheme()})
 ctx,cancel:=context.WithCancel(context.Background())
 w:=&window{Window:app.NewWindow("Scrcpy Batch"),ctx:ctx,adb:adb.New(),server:jar,options:scrcpy.DefaultOptions}
 w.build();w.SetOnClosed(cancel);w.track()
 w.async(w.refreshFrames)
 w.ShowAndRun();cancel();w.workers.Wait()
}
func(w *window)async(fn func()){w.workers.Add(1);go func(){defer w.workers.Done();fn()}()}
func(w *window)post(fn func()){if w.ctx.Err()==nil{fyne.Do(func(){if w.ctx.Err()==nil{fn()}})}}

func(w *window)build(){
 w.Resize(fyne.NewSize(1160,800));w.SetPadded(false)
 w.counts=widget.NewLabel("在线 0    已选 0")
 w.empty=widget.NewLabelWithStyle("正在连接 ADB…",fyne.TextAlignCenter,fyne.TextStyle{})
 w.grid=container.New(&gridLayout{})
 center:=container.NewStack(container.NewVScroll(w.grid),container.NewCenter(w.empty))
 w.logText=widget.NewLabel("");w.logText.Wrapping=fyne.TextWrapBreak
 w.logs=container.NewVScroll(w.logText);w.logs.SetMinSize(fyne.NewSize(0,116));w.logs.Hide()
 w.summary=label("等待设备连接")
 footer:=container.NewStack(canvas.NewRectangle(panel),pad(12,4,container.NewVBox(container.NewBorder(nil,nil,widget.NewIcon(theme.HistoryIcon()),widget.NewLabel("Ctrl + 点击多选    ·    右键返回    ·    中键主页"),w.summary),w.logs)))
 title:=canvas.NewText("Scrcpy Batch",accent);title.TextSize=20;title.TextStyle=fyne.TextStyle{Bold:true}
 connect:=widget.NewButtonWithIcon("连接设备",theme.ContentAddIcon(),w.connect);connect.Importance=widget.HighImportance
 header:=container.NewHBox(container.NewCenter(title),pad(12,0,w.counts),layout.NewSpacer(),
  widget.NewButton("全选",func(){w.selectAll(true)}),widget.NewButton("取消全选",func(){w.selectAll(false)}),
  widget.NewButtonWithIcon("刷新",theme.ViewRefreshIcon(),w.track),widget.NewButtonWithIcon("画质",theme.SettingsIcon(),w.settings),
  widget.NewButtonWithIcon("日志",theme.ListIcon(),func(){if w.logs.Visible(){w.logs.Hide()}else{w.logs.Show();w.logs.ScrollToBottom()}}),connect)
 top:=container.NewStack(canvas.NewRectangle(panel),pad(14,10,container.NewVBox(header,widget.NewSeparator(),w.toolbar())))
 w.SetContent(container.NewBorder(top,footer,nil,nil,pad(12,10,center)))
}

func(w *window)log(msg string){
 line:=time.Now().Format("15:04:05")+"    "+strings.TrimSpace(msg)
 w.summary.SetText(strings.SplitN(line,"\n",2)[0])
 w.lines=append(w.lines,line);if len(w.lines)>100{w.lines=w.lines[1:]}
 w.logText.SetText(strings.Join(w.lines,"\n"));w.logs.ScrollToBottom()
}

func(w *window)track(){
 if w.monitor!=nil{w.monitor()}
 ctx,cancel:=context.WithCancel(w.ctx);w.monitor=cancel
 w.async(func(){
  for ctx.Err()==nil{
   err:=w.adb.Track(ctx,func(devices []adb.Device){w.post(func(){if ctx.Err()==nil{w.update(devices)}})})
   if ctx.Err()!=nil{return}
   w.post(func(){if ctx.Err()==nil{w.update(nil);w.empty.SetText("ADB 连接失败，正在重试\n"+err.Error());w.log(err.Error())}})
   select{case <-ctx.Done():return;case <-time.After(5*time.Second):}
  }
 })
}

func(w *window)update(devices []adb.Device){
 old:=map[string]*tile{};for _,t:=range w.tiles{old[t.info.Serial]=t}
 w.tiles=nil;var objects []fyne.CanvasObject
 for _,d:=range devices{
  t:=old[d.Serial];delete(old,d.Serial)
  if t==nil||t.info!=d{
   if t!=nil&&t.cancel!=nil{t.cancel()}
   selected:=t!=nil&&t.check.Checked
   t=w.newTile(d);t.check.SetChecked(selected)
   if d.Online(){w.start(t)}
  }
  w.tiles=append(w.tiles,t);objects=append(objects,t.root)
 }
 for _,t:=range old{if t.cancel!=nil{t.cancel()};w.log(t.info.Serial+" 已断开")}
 w.grid.Objects=objects;w.grid.Refresh()
 if len(w.tiles)>0{w.empty.Hide()}else{w.empty.SetText("暂无设备\n连接 USB 并允许调试，或点击右上角「连接设备」");w.empty.Show()}
 w.count();w.log(fmt.Sprintf("设备列表已更新，共 %d 台",len(devices)))
}

func(w *window)newTile(d adb.Device)*tile{
 t:=&tile{info:d,box:canvas.NewRectangle(panel),state:widget.NewLabel(""),note:widget.NewLabel("")}
 t.box.CornerRadius=10;t.box.StrokeWidth=2;t.box.StrokeColor=panel
 t.check=widget.NewCheck("",func(v bool){if v{t.box.StrokeColor=accent}else{t.box.StrokeColor=panel};t.box.Refresh();w.count()})
 t.screen=newScreen(w.Canvas(),func()targets{return w.forScreen(t)},func(){t.check.SetChecked(!t.check.Checked)})
 t.retry=widget.NewButtonWithIcon("重试",theme.ViewRefreshIcon(),func(){w.start(t)});t.retry.Hide()
 t.note.Alignment=fyne.TextAlignCenter;t.note.Wrapping=fyne.TextWrapBreak
 t.state.Importance=widget.WarningImportance
 if d.State=="unauthorized"{t.state.SetText("未授权");t.note.SetText("请在手机上允许 USB 调试")}else if !d.Online(){t.state.SetText("离线");t.note.SetText(d.State)}
 model:=d.Model;if model==""{model="Android"};title:=label(model);title.TextStyle.Bold=true
 header:=container.NewBorder(nil,nil,t.check,t.state,title)
 serial:=label(d.Serial);serial.Alignment=fyne.TextAlignCenter
 note:=container.NewVBox(layout.NewSpacer(),t.note,container.NewCenter(t.retry),layout.NewSpacer())
 display:=container.NewStack(canvas.NewRectangle(color.Black),t.screen,pad(8,0,note))
 t.root=container.NewStack(t.box,pad(7,4,container.NewBorder(header,serial,nil,nil,display)))
 return t
}

func(w *window)start(t *tile){
 if t.cancel!=nil{t.cancel()}
 t.screen.set(nil);t.retry.Hide();t.note.SetText("正在连接投屏…");t.state.Importance=widget.MediumImportance;t.state.SetText("连接中")
 ctx,cancel:=context.WithCancel(w.ctx);s:=scrcpy.New();t.cancel,t.session=cancel,s
 opts:=w.options
 w.async(func(){
  err:=s.Run(ctx,w.adb,t.info.Serial,w.server,opts)
  w.post(func(){
   if ctx.Err()!=nil||t.session!=s{return}
   t.session=nil;t.screen.set(nil);t.retry.Show();t.state.Importance=widget.DangerImportance;t.state.SetText("异常")
   reason:=fmt.Sprint(err);first:=[]rune(strings.SplitN(reason,"\n",2)[0]);t.note.SetText(string(first[:min(len(first),100)]));w.log(t.info.Serial+"  "+reason)
  })
 })
}

func(w *window)refreshFrames(){
 tick:=time.NewTicker(time.Second/25);defer tick.Stop();var pending atomic.Bool
 for {select{case <-w.ctx.Done():return;case <-tick.C:
  if pending.Swap(true){continue}
  w.post(func(){
   defer pending.Store(false)
   for _,t:=range w.tiles{
    if t.session==nil{continue};im:=t.session.Frame()
    if im==nil||im==t.screen.view.Image{continue}
    if t.screen.view.Image==nil{t.note.SetText("");t.state.Importance=widget.SuccessImportance;t.state.SetText("在线");w.log(t.info.Serial+"  投屏已连接")}
    t.screen.set(im)
   }
  })
 }}
}

func(w *window)count(){
 online,selected:=0,0;for _,t:=range w.tiles{if t.info.Online(){online++};if t.check.Checked{selected++}}
 w.counts.SetText(fmt.Sprintf("在线 %d    已选 %d",online,selected))
}
func(w *window)selectAll(v bool){for _,t:=range w.tiles{t.check.SetChecked(v)}}
func(w *window)forScreen(t *tile)targets{
 if !t.check.Checked{w.selectAll(false);t.check.SetChecked(true)}
 return w.live()
}
func(w *window)live()targets{
 var ts targets
 for _,t:=range w.tiles{if t.check.Checked&&t.session!=nil{if im:=t.session.Frame();im!=nil{b:=im.Bounds();ts=append(ts,target{t.session.Send,b.Dx(),b.Dy()})}}};return ts
}

// Keep small groups centered, and wrap larger groups into scrollable rows.
type gridLayout struct{height float32}
func(g *gridLayout)MinSize(_ []fyne.CanvasObject)fyne.Size{return fyne.NewSize(240,g.height)}
func(g *gridLayout)Layout(objects []fyne.CanvasObject,size fyne.Size){
 const gap=12
 n:=len(objects);if n==0{g.height=0;return}
 cols:=min(n,max(1,int((size.Width+gap)/250)))
 rows:=(n+cols-1)/cols
 width:=min(float32(320),(size.Width+gap)/float32(cols)-gap)
 height:=width*1.77+60
 if rows==1{height=min(height,max(360,size.Height));width=min(width,(height-60)/1.77+14)}
 g.height=float32(rows)*(height+gap)-gap
 left:=(size.Width-float32(cols)*(width+gap)+gap)/2
 for i,o:=range objects{o.Move(fyne.NewPos(left+float32(i%cols)*(width+gap),float32(i/cols)*(height+gap)));o.Resize(fyne.NewSize(width,height))}
}
