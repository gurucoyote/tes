// dialog-bestaetigen.js - einen harmlosen Dialogknopf druecken und pruefen,
// ob die Aktion gewirkt hat.
//
// dialog_druecken gibt zurueck:
//   { gedrueckt: true, bestaetigt: true|false, befund: "Fenster weg: ..." }
// bestaetigt false heisst NICHT, dass der Aufruf scheiterte - der Knopf wurde
// gedrueckt, nur ist aussen nichts sichtbar geworden (etwa weil die Wirkung
// nur im Fensterinneren liegt). Genau das ist der Fall, den ein Makro nicht
// als Erfolg verkaufen darf.

var harmlos = ["ok", "weiter", "schliessen", "schließen", "abbrechen", "nein"];
var ergebnis = { gedrueckt: [], unklar: [] };

var liste = dialog_liste();
log("Dialoge offen: " + liste.length);

for (var i = 0; i < liste.length; i++) {
  var d = liste[i];
  var titel = d.titel || "(ohne Titel)";
  var knoepfe = d.knoepfe || [];

  // Nur Knöpfe, die auf der Liste stehen. Alles andere wird gemeldet und
  // stehen gelassen.
  var ziel = "";
  for (var j = 0; j < knoepfe.length && ziel === ""; j++) {
    var klein = String(knoepfe[j].name).toLowerCase();
    for (var h = 0; h < harmlos.length; h++) {
      if (klein.indexOf(harmlos[h]) === 0) {
        ziel = knoepfe[j].name;
      }
    }
  }

  if (ziel === "") {
    log("- " + titel + ": kein harmloser Knopf, bleibt stehen");
    ergebnis.unklar.push(titel);
    continue;
  }

  var r;
  try {
    r = dialog_druecken(ziel, titel);
  } catch (e) {
    log("- " + titel + ": " + ziel + " nicht gedrueckt: " + e);
    ergebnis.unklar.push(titel);
    continue;
  }

  if (r.bestaetigt) {
    log("- " + titel + ": " + ziel + " bestätigt (" + r.befund + ")");
    ergebnis.gedrueckt.push(titel);
  } else {
    log("- " + titel + ": " + ziel + " unbestätigt (" + r.befund + ")");
    ergebnis.unklar.push(titel);
  }
}

log("");
log("bestätigt: " + ergebnis.gedrueckt.length + ", unklar: " + ergebnis.unklar.length);
if (ergebnis.unklar.length > 0) {
  log("Unklar: " + ergebnis.unklar.join(", "));
}
