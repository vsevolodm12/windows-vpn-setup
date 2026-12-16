if ($root.Current.ClassName -notlike 'Main_QMLTYPE*' -or $secret -notmatch '^https://|^http://127\.0\.0\.1:39733/demo$') {return 'no-window'}
$log=Join-Path $env:LOCALAPPDATA 'Happ\logs\subscription_log.txt'
function Imported {
 $ours=$false
 foreach ($line in (Get-Content -LiteralPath $log -Tail 1600 -ErrorAction SilentlyContinue)) {
  if ($line.Contains('Subscription being added: ')) { $ours=$line.Contains($secret) }
  if ($ours -and $line.Contains('added successfully:')) {return $true}
  if ($line.Contains('starting update from: ') -and $line.Contains($secret)) {return $true}
 }
 return $false
}
for ($i=0;$i -lt 24;$i++) {
 Start-Sleep -Milliseconds 400
 if (!(SameWindow)) {return 'no-window'}
 $elements=$root.FindAll([Windows.Automation.TreeScope]::Subtree,[Windows.Automation.Condition]::TrueCondition)
 $edit=$elements | Where-Object {$_.Current.AutomationId -like '*.StartDialog.TextField*'} | Select-Object -First 1
 $submit=$elements | Where-Object {$_.Current.AutomationId -like '*.StartDialog.Button*'} | Select-Object -First 1
 if ($edit -and $submit) {break}
 if ($i -gt 3 -and $elements.Count -ge 5) {break}
}
if ($edit -and $submit) {
 $field=$edit.GetCurrentPattern([Windows.Automation.ValuePattern]::Pattern)
 $field.SetValue($secret)
 for ($i=0;$i -lt 20;$i++) {
  Start-Sleep -Milliseconds 180
  if ($submit.Current.IsEnabled -and $field.Current.Value -ceq $secret) {break}
 }
 if (!$submit.Current.IsEnabled -or $field.Current.Value -cne $secret -or !(SameWindow)) {return 'not-filled'}
 $submit.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
} elseif (Imported) {
 return 'known'
} else {
 if (!(SameWindow)) {return 'no-window'}
 Start-Process -FilePath $path -ArgumentList ('happ://add/'+$secret)
}
for ($i=0;$i -lt 70;$i++) {
 Start-Sleep -Milliseconds 500
 if (Imported) {return 'imported'}
}
return 'not-confirmed'
