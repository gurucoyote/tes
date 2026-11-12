// Beispiel für chen gui: zeigt die Primitives in einem Fenster.
//   chen32.exe gui scripts/gui-beispiel.js &
//   chen32.exe read "chen gui Beispiel"

window({
  title: "chen gui Beispiel",
  width: 720,
  height: 460,
  statusBar: "bereit",

  children: [
    label({text: "Datei wählen:"}),

    hbox({
      children: [
        lineEdit({text: "C:\\Temp\\bericht.docx", onTextChanged: () => log("Pfad geändert")}),
        pushButton({text: "Durchsuchen", onClick: () => messageBox("Noch nicht angebunden")}),
      ],
    }),

    splitter({
      children: [
        tree({
          nodes: [
            {text: "C:\\", children: [
              {text: "Users", children: [{text: "Spernau"}]},
              {text: "Windows"},
            ]},
          ],
        }),
        table({
          columns: ["Name", "Größe"],
          rows: [
            ["Bericht.docx", "24 KB"],
            ["Tabelle.xlsx", "88 KB"],
            ["notizen.txt", "2 KB"],
          ],
        }),
      ],
    }),

    groupBox({
      title: "Optionen",
      children: [
        checkBox({text: "Schreibgeschützt", checked: true}),
        hbox({
          children: [
            radioButton({text: "Alle"}),
            radioButton({text: "Nur Text"}),
          ],
        }),
        comboBox({items: ["klein", "mittel", "groß"], selected: 1}),
      ],
    }),

    hbox({
      children: [
        label({text: "Notiz:"}),
        textEdit({text: "Eine Zeile", readOnly: false}),
      ],
    }),

    hbox({
      children: [
        pushButton({text: "OK", onClick: () => { log("OK geklickt"); close(); }}),
        pushButton({text: "Abbrechen", onClick: () => close()}),
      ],
    }),
  ],
})
