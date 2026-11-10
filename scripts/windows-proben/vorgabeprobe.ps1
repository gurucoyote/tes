# A message box whose default button is "No" - the case a name-based guess
# cannot get right. Run, then read: chen32.exe --report
Add-Type -AssemblyName System.Windows.Forms
[void][System.Windows.Forms.MessageBox]::Show(
  "Vorgabe ist Nein, nicht Ja.",
  "Vorgabeprobe",
  [System.Windows.Forms.MessageBoxButtons]::YesNo,
  [System.Windows.Forms.MessageBoxIcon]::Question,
  [System.Windows.Forms.MessageBoxDefaultButton]::Button2)
