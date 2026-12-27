// Drives and measures windows on a hosted macOS runner, for the trial checks
// beside this file. Every command prints one line of JSON.
//
//   macwin info                      what this process may do, and the display
//   macwin windows <pid>             the process's windows, from the window server
//   macwin buttons <pid>             each window's own buttons, from accessibility
//   macwin all                       every window on the display, of any process
//   macwin move <x> <y>              the pointer, with nothing pressed
//   macwin click <x> <y> <count>     a pointer click, or a double-click
//   macwin drag <x1> <y1> <x2> <y2>  press, move, let go
//   macwin command <key code>        a key with Command held
//   macwin menu <pid> <menu> <item>  a menu item, through accessibility
//   macwin place <pid> <x> <y> <w> <h>        the first window, through accessibility
//   macwin fullscreen <pid> <on|off>          the first window, through accessibility
//
// Points are the display's, from its top left.
import AppKit
import ApplicationServices
import Foundation

func out(_ value: Any) -> Never {
  let data = try! JSONSerialization.data(withJSONObject: value, options: [.sortedKeys])
  print(String(data: data, encoding: .utf8)!)
  exit(0)
}

func fail(_ why: String) -> Never {
  FileHandle.standardError.write((why + "\n").data(using: .utf8)!)
  exit(1)
}

let args = Array(CommandLine.arguments.dropFirst())

func number(_ i: Int) -> Double {
  guard i < args.count, let n = Double(args[i]) else { fail("argument \(i) isn't a number") }
  return n
}

func pid() -> pid_t { pid_t(number(1)) }

func post(_ type: CGEventType, _ at: CGPoint, clicks: Int64 = 1) {
  guard let e = CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: at, mouseButton: .left) else {
    fail("couldn't make a pointer event")
  }
  e.setIntegerValueField(.mouseEventClickState, value: clicks)
  e.post(tap: .cghidEventTap)
}

func pause(_ ms: UInt32) { usleep(ms * 1000) }

func attribute(_ el: AXUIElement, _ name: String) -> CFTypeRef? {
  var value: CFTypeRef?
  return AXUIElementCopyAttributeValue(el, name as CFString, &value) == .success ? value : nil
}

func elements(_ el: AXUIElement, _ name: String) -> [AXUIElement] {
  (attribute(el, name) as? [AXUIElement]) ?? []
}

func box(_ el: AXUIElement) -> CGRect? {
  guard let p = attribute(el, kAXPositionAttribute), let s = attribute(el, kAXSizeAttribute) else { return nil }
  var point = CGPoint.zero
  var size = CGSize.zero
  AXValueGetValue(p as! AXValue, .cgPoint, &point)
  AXValueGetValue(s as! AXValue, .cgSize, &size)
  return CGRect(origin: point, size: size)
}

func plain(_ r: CGRect) -> [String: Double] {
  ["x": r.origin.x, "y": r.origin.y, "w": r.width, "h": r.height]
}

func windowsOf(_ pid: pid_t) -> [AXUIElement] {
  elements(AXUIElementCreateApplication(pid), kAXWindowsAttribute)
}

switch args.first {
case "info":
  // The display less its menu bar and Dock, turned to top-left points.
  let screen = NSScreen.screens[0]
  let v = screen.visibleFrame
  out([
    "accessibility": AXIsProcessTrusted(),
    "postEvents": CGPreflightPostEventAccess(),
    "display": plain(CGRect(x: 0, y: 0, width: screen.frame.width, height: screen.frame.height)),
    "free": plain(CGRect(x: v.minX, y: screen.frame.height - v.maxY, width: v.width, height: v.height)),
    "displays": NSScreen.screens.count,
    "system": ProcessInfo.processInfo.operatingSystemVersionString,
  ])
case "windows":
  let owner = pid()
  let all = CGWindowListCopyWindowInfo([.optionAll, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
  var found: [[String: Any]] = []
  for w in all where (w[kCGWindowOwnerPID as String] as? Int32) == owner && (w[kCGWindowLayer as String] as? Int) == 0 {
    guard let b = w[kCGWindowBounds as String] as? NSDictionary, let r = CGRect(dictionaryRepresentation: b as CFDictionary) else { continue }
    // The app keeps small helper windows that are never shown.
    if r.width < 300 || r.height < 200 { continue }
    var one: [String: Any] = plain(r)
    one["id"] = w[kCGWindowNumber as String] as? Int ?? 0
    one["shown"] = (w[kCGWindowIsOnscreen as String] as? Bool) ?? false
    found.append(one)
  }
  out(found)
case "all":
  let every = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
  out(every.compactMap { w -> [String: Any]? in
    guard let b = w[kCGWindowBounds as String] as? NSDictionary, let r = CGRect(dictionaryRepresentation: b as CFDictionary) else { return nil }
    var one: [String: Any] = plain(r)
    one["id"] = w[kCGWindowNumber as String] as? Int ?? 0
    one["layer"] = w[kCGWindowLayer as String] as? Int ?? 0
    one["owner"] = w[kCGWindowOwnerName as String] as? String ?? ""
    return one
  })
case "move":
  post(.mouseMoved, CGPoint(x: number(1), y: number(2)))
  pause(100)
  out(["moved": true])
case "buttons":
  out(windowsOf(pid()).map { w -> [String: Any] in
    var one: [String: Any] = [:]
    if let r = box(w) { one["window"] = plain(r) }
    for (key, name) in [("close", kAXCloseButtonAttribute), ("zoom", kAXZoomButtonAttribute), ("fullscreen", kAXFullScreenButtonAttribute)] {
      if let b = attribute(w, name), let r = box(b as! AXUIElement) { one[key] = plain(r) }
    }
    one["isFullScreen"] = (attribute(w, "AXFullScreen") as? Bool) ?? false
    return one
  })
case "click":
  let at = CGPoint(x: number(1), y: number(2))
  post(.mouseMoved, at)
  pause(200)
  for i in 1...Int64(number(3)) {
    post(.leftMouseDown, at, clicks: i)
    pause(40)
    post(.leftMouseUp, at, clicks: i)
    pause(80)
  }
  out(["clicked": true])
case "drag":
  let a = CGPoint(x: number(1), y: number(2))
  let b = CGPoint(x: number(3), y: number(4))
  post(.mouseMoved, a)
  pause(200)
  post(.leftMouseDown, a)
  pause(100)
  for i in 1...20 {
    let t = Double(i) / 20
    post(.leftMouseDragged, CGPoint(x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t))
    pause(20)
  }
  pause(100)
  post(.leftMouseUp, b)
  out(["dragged": true])
case "command":
  for down in [true, false] {
    guard let e = CGEvent(keyboardEventSource: nil, virtualKey: CGKeyCode(number(1)), keyDown: down) else { fail("couldn't make a key event") }
    e.flags = .maskCommand
    e.post(tap: .cghidEventTap)
    pause(40)
  }
  out(["pressed": true])
case "menu":
  guard args.count == 4, let bar = attribute(AXUIElementCreateApplication(pid()), kAXMenuBarAttribute) else { fail("no menu bar to read") }
  for menu in elements(bar as! AXUIElement, kAXChildrenAttribute) where (attribute(menu, kAXTitleAttribute) as? String) == args[2] {
    for list in elements(menu, kAXChildrenAttribute) {
      for item in elements(list, kAXChildrenAttribute) where (attribute(item, kAXTitleAttribute) as? String) == args[3] {
        let r = AXUIElementPerformAction(item, kAXPressAction as CFString)
        if r != .success { fail("pressing the item answered \(r.rawValue)") }
        out(["pressed": true])
      }
    }
  }
  fail("no menu item \(args[2]) > \(args[3])")
case "place":
  guard let w = windowsOf(pid()).first else { fail("no window to place") }
  var point = CGPoint(x: number(2), y: number(3))
  var size = CGSize(width: number(4), height: number(5))
  AXUIElementSetAttributeValue(w, kAXPositionAttribute as CFString, AXValueCreate(.cgPoint, &point)!)
  let r = AXUIElementSetAttributeValue(w, kAXSizeAttribute as CFString, AXValueCreate(.cgSize, &size)!)
  if r != .success { fail("setting the size answered \(r.rawValue)") }
  out(["placed": true])
case "fullscreen":
  guard args.count == 3, let w = windowsOf(pid()).first else { fail("no window to set") }
  let r = AXUIElementSetAttributeValue(w, "AXFullScreen" as CFString, (args[2] == "on") as CFBoolean)
  if r != .success { fail("setting full screen answered \(r.rawValue)") }
  out(["set": true])
default:
  fail("unknown command")
}
