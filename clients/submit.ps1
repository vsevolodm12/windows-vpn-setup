if (![SotaForm]::Click($view,[int]($after[0]/2),$after[2])) {return 'not-submitted'}
Start-Sleep -Seconds 4
for ($n=0;$n -lt 12;$n++) {
 if (!(OwnView)) {return 'submitted'}
 if (![SotaForm]::Inspect($h)) {return 'submitted'}
 Start-Sleep -Seconds 1
}
return 'check-login'
