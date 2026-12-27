// A hidden page of the app's own Electron that reads bunki's feed at a set pace.
// Arguments: a folder for its data, the server's origin, how many long answers it
// reads first, how it reads, and for how many seconds.
//
//   busy   after each piece the main thread is busy for as long as 512 KiB in
//          5 seconds gives
//   waits  the same pace, waiting instead of busy
//   fast   reads whatever is there, at once
//   stops  reads one piece and no more
const { app, BrowserWindow } = require("electron");

const [, , data, origin, long, how, seconds] = process.argv;
app.setPath("userData", data);
app.whenReady().then(async () => {
  const win = new BrowserWindow({ show: false, webPreferences: { backgroundThrottling: false } });
  await win.loadURL(`${origin}/look`);
  const said = await win.webContents.executeJavaScript(`(async () => {
    const how = "${how}", whole = ${Number(seconds)} * 1000;
    for (let i = 0; i < ${Number(long)}; i++) await (await fetch("/api/tasks/d1/conversation")).arrayBuffer();
    const r = await fetch("/api/feed", { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"windows":[{"workspace":"/ws","open":"x"}]}' });
    const reader = r.body.getReader();
    const began = performance.now(), past = () => performance.now() - began;
    const pieces = []; let bytes = 0, end = "still open";
    const over = new Promise((r) => setTimeout(() => r("over"), whole));
    while (past() < whole) {
      let got;
      try { got = await Promise.race([reader.read(), over]); } catch (e) { end = String(e); break; }
      if (got === "over") break;
      if (got.done) { end = "ended"; break; }
      bytes += got.value.length;
      if (pieces.length < 12) pieces.push((got.value.length >> 10) + " KiB at " + (past() / 1000).toFixed(1));
      if (how === "stops") { await over; break; }
      if (how === "fast") continue;
      const until = Math.min(bytes / (512 * 1024) * 5000, whole);
      if (how === "busy") while (past() < until);
      else await new Promise((r) => setTimeout(r, until - past()));
    }
    return JSON.stringify({ status: r.status, kib: Math.round(bytes / 1024), pieces, seconds: Math.round(past() / 100) / 10, end });
  })()`);
  console.log("PAGE " + said);
  app.exit(0);
});
