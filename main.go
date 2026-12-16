package main

import (
 _ "embed"
 "log"
 "os"

 "fyne.io/fyne/v2/app"
 "scrcpy_batch/internal/ui"
)

//go:embed assets/scrcpy-server
var server []byte

func main(){
 dir,err:=os.MkdirTemp("","scrcpy-batch-");if err!=nil{log.Print(err);return};defer os.RemoveAll(dir)
 jar:=dir+"/scrcpy-server.jar"
 if err=os.WriteFile(jar,server,0600);err!=nil{log.Print(err);return}
 ui.Run(app.NewWithID("io.github.jcleng.scrcpy_batch"),jar)
}
