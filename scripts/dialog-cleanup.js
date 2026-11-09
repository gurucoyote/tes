// dialog-cleanup.js - look at open dialogs and report them. Reads only.
//
// Usage: chen32.exe --makro scripts/dialog-cleanup.js
//
// Each dialog is listed with its title, its buttons and a guess whether the
// button is harmless. Nothing is pressed: this is the inspection pass before
// dialog-confirm.js or dialogPress() touch anything.

var harmless = ["ok", "continue", "close", "cancel", "no"];
var dialogs = dialogList();
log("dialogs open: " + dialogs.length);

for (var i = 0; i < dialogs.length; i++) {
  var d = dialogs[i];
  var title = d.title || "(no title)";
  log("");
  log("[" + (i + 1) + "] " + title);
  log("    process: " + d.process + " (pid " + d.pid + ")");
  if (d.texts && d.texts.length > 0) {
    log("    text: " + d.texts.join(" / "));
  }
  var buttons = d.buttons || [];
  if (buttons.length === 0) {
    log("    no buttons");
  }
  for (var j = 0; j < buttons.length; j++) {
    var b = buttons[j];
    var guess = "unknown";
    var small = String(b.name).toLowerCase();
    for (var h = 0; h < harmless.length; h++) {
      if (small.indexOf(harmless[h]) === 0) {
        guess = "harmless";
      }
    }
    log("    button: " + b.name + " (" + guess + ")" + (b.default ? " - default" : ""));
  }
}

log("");
if (dialogs.length === 0) {
  log("done. nothing open, nothing pressed - this macro only reads.");
} else {
  log("done. " + dialogs.length + " dialogs listed, nothing pressed - this macro only reads.");
}
