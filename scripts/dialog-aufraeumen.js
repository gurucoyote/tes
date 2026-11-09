// dialog-aufraeumen.js - offene Dialoge melden und einschaetzen.
//
// Erstes Makro in chen (Stufe 5). Es liest nur: keine Taste, kein Klick.
// Die Einschaetzung ist eine Empfehlung im Bericht, keine Aktion - den Knopf
// druecken bleibt eine eigene Entscheidung.

var harmlos = ["ok", "weiter", "schliessen", "schließen", "abbrechen", "cancel", "nein"];

var liste = dialog_liste();
log("Dialoge offen: " + liste.length);

for (var i = 0; i < liste.length; i++) {
  var d = liste[i];
  var titel = d.titel || "(ohne Titel)";
  var eingebettet = d.eingebettet ? "eingebettet" : "eigenes Fenster";
  log("");
  log((i + 1) + ". " + titel + "  [" + d.klasse + ", " + eingebettet + ", " + d.prozess + "]");

  var namen = [];
  var vorschlag = "";
  var knoepfe = d.knoepfe || [];
  for (var j = 0; j < knoepfe.length; j++) {
    var k = knoepfe[j];
    namen.push(k.name + (k.vorgabe ? " (vorgabe)" : ""));
    var klein = String(k.name).toLowerCase();
    for (var h = 0; h < harmlos.length; h++) {
      if (vorschlag === "" && klein.indexOf(harmlos[h]) === 0) {
        vorschlag = k.name;
      }
    }
  }
  log("   Knoepfe: " + (namen.length ? namen.join(", ") : "keine"));
  if (d.felder && d.felder.length) {
    log("   Felder:  " + d.felder.join(", "));
  }
  if (d.texte && d.texte.length) {
    log("   Text:    " + d.texte.join(" / "));
  }
  log("   Einschaetzung: " + (vorschlag ? "harmlos, Vorschlag \"" + vorschlag + "\"" : "bitte ansehen, kein Standardknopf erkannt"));
}

log("");
log("Fertig. Nichts gedrueckt - chen liest in diesem Makro nur.");
