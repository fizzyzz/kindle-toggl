import AppKit
import Foundation

let app = NSApplication.shared
app.setActivationPolicy(.accessory)
let menu = NSMenu()
let edit = menu.addItem(withTitle:"Правка",action:nil,keyEquivalent:"")
let sub = NSMenu(title:"Правка")
sub.addItem(withTitle:"Вставить",action:#selector(NSText.paste(_:)),keyEquivalent:"v")
sub.addItem(withTitle:"Выделить всё",action:#selector(NSText.selectAll(_:)),keyEquivalent:"a")
edit.submenu = sub
app.mainMenu = menu
let base = URL(fileURLWithPath: "/Volumes/Kindle/toggl-timer",isDirectory:true)
func prompt(_ title:String,_ message:String,_ action:String?=nil,_ view:NSView?=nil)->Bool {
 let a=NSAlert()
 a.messageText=title
 a.informativeText=message
 if let v=view {a.accessoryView=v; a.window.initialFirstResponder=v}
 a.addButton(withTitle:action ?? "OK")
 if action != nil {a.addButton(withTitle:"Отмена")}
 app.activate(ignoringOtherApps:true)
 return a.runModal() == .alertFirstButtonReturn
}
func fail(_ s:String)->Never{_ = prompt("Kindle · Toggl Track",s);exit(1)}
class NoRedirect:NSObject, URLSessionTaskDelegate {
 func urlSession(_ session:URLSession,task:URLSessionTask,willPerformHTTPRedirection response:HTTPURLResponse,newRequest request:URLRequest,completionHandler:@escaping(URLRequest?)->Void){completionHandler(nil)}
}
struct Me:Decodable{let id:Int64;let default_workspace_id:Int64}
struct Project:Decodable{let id:Int64;let workspace_id:Int64;let name:String;let active:Bool?}
struct Config:Codable{let User:Int64;let Token:String;let Description:String;let Project:Int64;let Workspace:Int64}
let session=URLSession(configuration:.ephemeral,delegate:NoRedirect(),delegateQueue:.main)
func fetch<T:Decodable>(_ path:String,_ token:String,as:T.Type)->T?{
 var r=URLRequest(url:URL(string:"https://api.track.toggl.com/api/v9/me"+path)!)
 r.timeoutInterval=15
 r.setValue("Basic "+Data((token+":api_token").utf8).base64EncodedString(),forHTTPHeaderField:"Authorization")
 var done=false
 var result:T?
 session.dataTask(with:r){data,res,err in
   if let data=data,(res as? HTTPURLResponse)?.statusCode==200{result=try? JSONDecoder().decode(T.self,from:data)}
   done=true
 }.resume()
 while !done {RunLoop.current.run(until:Date(timeIntervalSinceNow:0.05))}
 return result
}
func checkDisk()->Bool{
 let marker=base.appendingPathComponent("version")
 return (try? String(contentsOf:marker,encoding:.utf8))=="Kindle Toggl 0.2\n" && FileManager.default.fileExists(atPath:base.appendingPathComponent("timer").path)
}
if !checkDisk(){fail("Подключи Kindle с установленным Kindle Toggl к Mac и открой это приложение ещё раз.")}
let field=NSSecureTextField(frame:NSRect(x:0,y:0,width:375,height:26))
field.placeholderString="API token из профиля Toggl Track"
field.allowsEditingTextAttributes=false
var me:Me?
var token=""
var title="Подключить Kindle к Toggl Track"
while me==nil{
 if !prompt(title,"Вставь API-токен из профиля Toggl Track. Он даёт доступ к аккаунту. Проверка и загрузка проектов пройдут напрямую через Toggl. До первого запуска плагина токен будет доступен на USB-диске Kindle в открытом виде. Затем плагин перенесёт его во внутреннюю память устройства.", "Проверить", field){exit(0)}
 token=field.stringValue.trimmingCharacters(in:.whitespacesAndNewlines)
 field.stringValue=""
 if token.count>8 && !token.contains(":"){ me=fetch("",token,as:Me.self) }
 title="Проверь токен и подключение к интернету"
}
let projects=fetch("/projects",token,as:[Project].self)?.filter{$0.active != false}.sorted{$0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending}
guard let all = projects, !all.isEmpty else {fail("Не удалось загрузить активные проекты. Проверь доступ к Reading и повтори подключение.")}
let matches = all.filter{$0.name.trimmingCharacters(in:.whitespacesAndNewlines).lowercased()=="reading"}
let choices = matches.isEmpty ? all : matches
let view=NSView(frame:NSRect(x:0,y:0,width:380,height:110))
let name=NSTextField(frame:NSRect(x:0,y:61,width:380,height:25))
name.stringValue="Чтение"
let list=NSPopUpButton(frame:NSRect(x:0,y:0,width:380,height:28))

for p in choices {list.menu?.addItem(withTitle:p.name+"  ·  "+String(p.workspace_id),action:nil,keyEquivalent:"")}
for (label,y) in [("Если название книги неизвестно",89),("Проект Toggl Track",30)]{let l=NSTextField(labelWithString:label);l.sizeToFit();l.setFrameOrigin(NSPoint(x:0,y:y));view.addSubview(l)}
view.addSubview(name);view.addSubview(list)
list.selectItem(at:0)
if !prompt("Книги в Toggl Track", (matches.isEmpty ? "Reading не найден. Выбери подходящий проект или нажми «Отмена». " : "")+"После остановки таймера Kindle отправит название книги, время начала и длительность в выбранный проект. Они будут видны участникам с доступом к записям.", "Сохранить на Kindle",view){exit(0)}
let p=choices[list.indexOfSelectedItem]
let desc=name.stringValue.trimmingCharacters(in:.whitespacesAndNewlines)
let cfg=Config(User:me!.id,Token:token,Description:desc.isEmpty ? "Чтение":String(desc.prefix(150)),Project:p.id,Workspace:p.workspace_id)
if !checkDisk(){fail("Kindle отключён. Попробуй подключить его ещё раз.")}
do {
 let data=try JSONEncoder().encode(cfg)
 let dest=base.appendingPathComponent("pair.json")
 try data.write(to:dest,options:.atomic)
 if try Data(contentsOf:dest) != data {fail("Не удалось проверить сохранение.")}
} catch {fail("Не удалось записать настройки на Kindle. Проверь доступ к съёмному диску.")}
_ = prompt("Аккаунт проверен","Настройки сохранены. После безопасного извлечения открой Toggl Timer на Kindle. Для проверки связи открой Toggl Settings.")
