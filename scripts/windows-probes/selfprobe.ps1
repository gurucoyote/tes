# Own probe for chen: a message box with a title nobody else uses.
# Run it in a background call - the box blocks its own script until it is
# pressed, and a foreground box would block the shell that started it.
Add-Type -AssemblyName System.Windows.Forms
[void][System.Windows.Forms.MessageBox]::Show(
  "Self probe for chen. This box belongs to no real program.",
  "chen self probe",
  [System.Windows.Forms.MessageBoxButtons]::OK,
  [System.Windows.Forms.MessageBoxIcon]::Information)
