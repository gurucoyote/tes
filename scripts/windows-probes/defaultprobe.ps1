# A message box whose default button is "No" - the case a name-based guess
# cannot get right. Run, then read: chen32.exe read --dialogs
Add-Type -AssemblyName System.Windows.Forms
[void][System.Windows.Forms.MessageBox]::Show(
  "The default is No, not Yes.",
  "Default probe",
  [System.Windows.Forms.MessageBoxButtons]::YesNo,
  [System.Windows.Forms.MessageBoxIcon]::Question,
  [System.Windows.Forms.MessageBoxDefaultButton]::Button2)
