# Own probe for chen: a message box with a title nobody else uses.
# Run it in a background call - the box blocks its own script until it is
# pressed, and a foreground box would block the shell that started it.
Add-Type -AssemblyName System.Windows.Forms
[void][System.Windows.Forms.MessageBox]::Show(
  "Eigenprobe fuer chen. Diese Box gehoert keinem echten Programm.",
  "chen eigenprobe",
  [System.Windows.Forms.MessageBoxButtons]::OK,
  [System.Windows.Forms.MessageBoxIcon]::Information)
