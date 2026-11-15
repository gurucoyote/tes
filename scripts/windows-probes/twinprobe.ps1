# Twins: two buttons with the same name and one button with a changing name.
#
# Purpose: make the two preconditions from docs/umsetzungsplan-lehren-2026-11-13.md
# testable.
#
# First part, ambiguity: two buttons with identical stable fields. Both carry the
# text "OK" and the Control.Name "twin", so they share one AutomationId. One sits
# directly in the form, one inside a GroupBox, so they differ in depth and in
# path. That checks whether depth and path get mistaken for identity.
#
# Second part, changing name: a button whose text alternates between "Page 1"
# and "Page 2" while its AutomationId stays "Body". This imitates Word's document
# body: the name changes with the page number, the identifier does not. A lookup
# that hangs on the name loses it.
#
# Control: a button "Unique" that behaves normally. It shows that a failure on
# the twins does not simply mean "chen cannot do it".
#
# The counter at the top is the only readable effect. It shows A, B and C. Which
# number moves tells which button was hit. If none moves, the press was refused.
#
# Procedure (in a second shell while this window is open):
#
#   chen32.exe windows
#       expected: one window "Twins", with a number
#
#   chen32.exe read Twins
#       expected: in the tree twice  Button "OK" [id=twin], once directly under
#                 the window and once deeper inside the group; plus
#                 Button "Unique" and Button "Page 1" [id=Body]
#
#   chen32.exe press OK --in Twins --dry-run
#       then:         "found:" with exactly one path, no hint of the second one.
#                     chen takes the first hit for the only one.
#       after phase 2: refusal naming both paths, nothing pressed
#
#   chen32.exe press OK --in Twins --yes
#       then:         presses the first one, one number in the counter goes up.
#                     Which one is not predictable, and that is the bug.
#
#   chen32.exe press Unique --in Twins --dry-run
#       expected: "found:" with one path. The control.
#
#   chen32.exe press id:Body --in Twins --dry-run
#       three times, about one second apart
#       expected: found all three times, although the name changes
#
#   chen32.exe press "Page 1" --in Twins --dry-run
#       twice, about one second apart
#       expected: found once, "no press ..." once. That is the bug the
#                 identifier prevents, and it is visible here.
#
# Note: find and press both accept the prefix id: and both accept the window
# binding --in. find looks for text in the name, an id: is compared exactly.
# On 2026-11-14 find could do neither yet (chen-6ot).
#
# Measured on 2026-11-14 with chen32.exe (386), state before phase 2:
#
#   read Twins
#       twice Button "OK" [id=twin], once under /Group, once directly under the
#       window. The twins really are identical.
#
#   press OK --in Twins --dry-run
#       found: /Group/Button. The second twin does not appear, there is no hint
#       of ambiguity.
#
#   press OK --in Twins --yes
#       presses /Group/Button, counter afterwards A=1 B=0 C=0. The wrong button,
#       without asking. The verdict in the act log reads "unverifiable - window
#       set unchanged (legacy layer, no readable state)", so at least not
#       "pressed".
#
#   press id:Body --in Twins --dry-run, three times
#       found all three times while the name alternated between "Page 1" and
#       "Page 2".
#
#   find id:Body --in Twins
#       one hit, exact. Before that find knew neither id: nor --in.
#
#   find OK --in Twins
#       two hits with both paths. find shows the ambiguity, press still keeps
#       quiet about it.
#
# The gate after phase 2: press OK names both paths and refuses, and A, B and C
# stay at 0.
#
# Encoding: the file has a UTF-8 BOM, otherwise PowerShell 5 reads the umlauts
# as ANSI and the names arrive mangled in the tree.

Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Twins"
$form.Width = 420
$form.Height = 340
$form.StartPosition = "CenterScreen"

$counter = New-Object System.Windows.Forms.Label
$counter.Name = "counter"
$counter.Text = "A=0 B=0 C=0"
$counter.Left = 20; $counter.Top = 20; $counter.Width = 360
$form.Controls.Add($counter)

$script:a = 0
$script:b = 0
$script:c = 0
function Show-Counts {
    $counter.Text = "A=" + $script:a + " B=" + $script:b + " C=" + $script:c
}

$group = New-Object System.Windows.Forms.GroupBox
$group.Text = "Twins"
$group.Left = 20; $group.Top = 60; $group.Width = 360; $group.Height = 80
$form.Controls.Add($group)

# Twin A, deeper, inside the group.
$twinA = New-Object System.Windows.Forms.Button
$twinA.Name = "twin"
$twinA.Text = "OK"
$twinA.Left = 20; $twinA.Top = 25; $twinA.Width = 120
$twinA.Add_Click({ $script:a++; Show-Counts })
$group.Controls.Add($twinA)

# Twin B, shallower, directly in the form. Same stable fields as A.
$twinB = New-Object System.Windows.Forms.Button
$twinB.Name = "twin"
$twinB.Text = "OK"
$twinB.Left = 20; $twinB.Top = 160; $twinB.Width = 120
$twinB.Add_Click({ $script:b++; Show-Counts })
$form.Controls.Add($twinB)

# Control: uniquely named and uniquely identified.
$unique = New-Object System.Windows.Forms.Button
$unique.Name = "unique"
$unique.Text = "Unique"
$unique.Left = 160; $unique.Top = 160; $unique.Width = 120
$unique.Add_Click({ $script:c++; Show-Counts })
$form.Controls.Add($unique)

# Changing name, fixed identifier: imitates Word's document body.
$changing = New-Object System.Windows.Forms.Button
$changing.Name = "Body"
$changing.Text = "Page 1"
$changing.Left = 20; $changing.Top = 210; $changing.Width = 260
$changing.Add_Click({ $script:c++; Show-Counts })
$form.Controls.Add($changing)

$script:page = 1
$timer = New-Object System.Windows.Forms.Timer
$timer.Interval = 800
$timer.Add_Tick({
    if ($script:page -eq 1) { $script:page = 2 } else { $script:page = 1 }
    $changing.Text = "Page " + $script:page
})
$timer.Start()

Write-Host "Twins is running."
Write-Host "  Counters: A=twin inside the group, B=twin in the form, C=control"
Write-Host "  Timer:    the button with id=Body alternates between Page 1 and Page 2"
Write-Host "  Close with the window cross or Alt+F4."

[void]$form.ShowDialog()
