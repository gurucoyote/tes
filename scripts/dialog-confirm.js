// dialog-confirm.js - press a harmless dialog button and check that it worked.
//
// Usage: tes32.exe macro scripts/dialog-confirm.js
//
// dialogPress returns:
//   { pressed: true, confirmed: true|false, finding: "window gone: ..." }
// confirmed false does NOT mean the call failed - the button was pressed, but
// nothing outside the window changed (the effect stayed inside). A macro must
// not sell that as success.

// Whole names only: "no" at the start of a name also fits "Now restart".
var harmless = ["ok", "continue", "close", "cancel", "no"];

// A dialog that is not in front is raised by the action, which is disruptive.
// Set this to true when the dialogs are meant to be pressed anyway; the
// command line needs --yes for the same thing.
var allowForeground = false;
var result = { pressed: [], unclear: [] };

var dialogs = dialogList();
log("dialogs open: " + dialogs.length);

for (var i = 0; i < dialogs.length; i++) {
  var d = dialogs[i];
  var title = d.title || "(no title)";
  var buttons = d.buttons || [];

  var target = "";
  for (var j = 0; j < buttons.length && target === ""; j++) {
    var small = String(buttons[j].name).toLowerCase().replace(/&/g, "").trim();
    for (var h = 0; h < harmless.length; h++) {
      if (small === harmless[h]) {
        target = buttons[j].name;
      }
    }
  }

  if (target === "") {
    log("- " + title + ": no harmless button, left alone");
    result.unclear.push(title);
    continue;
  }

  var r;
  try {
    r = dialogPress(target, title, {yes: allowForeground});
  } catch (e) {
    log("- " + title + ": " + target + " not pressed: " + e);
    result.unclear.push(title);
    continue;
  }

  if (r.confirmed) {
    log("- " + title + ": " + target + " confirmed (" + r.finding + ")");
    result.pressed.push(title);
  } else {
    log("- " + title + ": " + target + " not confirmed (" + r.finding + ")");
    result.unclear.push(title);
  }
}

log("");
log("confirmed: " + result.pressed.length + ", unclear: " + result.unclear.length);
if (result.unclear.length > 0) {
  log("unclear: " + result.unclear.join(", "));
}
