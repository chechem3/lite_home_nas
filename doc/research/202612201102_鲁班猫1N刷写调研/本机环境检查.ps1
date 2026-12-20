$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$env:WSL_UTF8 = '1'
'=== OS ==='
(Get-CimInstance Win32_OperatingSystem).Caption
'=== Disks ==='
Get-Disk | Sort-Object Number | Format-Table Number, FriendlyName, BusType, @{n='SizeGB';e={[math]::Round($_.Size/1GB,1)}}, PartitionStyle -AutoSize | Out-String -Width 200
'=== USB / removable disk drives ==='
Get-CimInstance Win32_DiskDrive | Where-Object { $_.InterfaceType -eq 'USB' -or $_.MediaType -match 'Removable' } | Format-Table Model, InterfaceType, MediaType, @{n='SizeGB';e={[math]::Round($_.Size/1GB,1)}} -AutoSize | Out-String -Width 200
'=== Card reader devices ==='
Get-CimInstance Win32_PnPEntity | Where-Object { $_.Name -match 'Card Reader|CardReader|Multi-Card|SD Card|SD-MMC|MMC Controller|SD Host Controller' } | Select-Object -ExpandProperty Name | Sort-Object -Unique
'=== Installed programs matching flashing / build tools ==='
$keys = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*','HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*'
Get-ItemProperty $keys | Where-Object { $_.DisplayName -match 'Etcher|Rufus|RKDev|DriverAss|SD_Firmware|SDDisk|7-Zip|WinRAR|VMware|VirtualBox|MobaXterm|balena|DiskGenius|Paragon|Ubuntu|Debian|Docker' } | Select-Object DisplayName, DisplayVersion | Sort-Object DisplayName | Format-Table -AutoSize | Out-String -Width 200
'=== Tool commands on PATH ==='
foreach ($n in 'RKDevTool','SD_Firmware_Tool','DriverInstall','upgrade_tool','rkdeveloptool','balenaEtcher','etcher','rufus','7z','git','python','wsl') { $c = Get-Command $n -ErrorAction SilentlyContinue; if ($c) { "$n -> $($c.Source)" } }
'=== WSL ==='
(wsl.exe -l -v 2>&1 | Out-String)
'=== Rockchip USB devices currently connected (VID 2207) ==='
Get-CimInstance Win32_PnPEntity | Where-Object { $_.DeviceID -match 'VID_2207' -or $_.Name -match 'Rockchip|Maskrom|LOADER' } | Select-Object Name, DeviceID | Format-Table -AutoSize | Out-String -Width 220
'=== Tool executables / images under common folders (depth 3) ==='
$roots = @("$env:USERPROFILE\Downloads","$env:USERPROFILE\Desktop","$env:USERPROFILE\Documents","D:\","C:\Program Files","C:\Program Files (x86)")
foreach ($r in $roots) { if (Test-Path $r) { Get-ChildItem -Path $r -Recurse -Depth 3 -Include 'RKDevTool*','SD_Firmware_Tool*','DriverInstall*','upgrade_tool*','*DriverAssitant*','*SDDiskTool*','*Linux_Upgrade_Tool*','*lubancat*.img','*lubancat*.zip','*LubanCat_Linux*SDK*' -ErrorAction SilentlyContinue | Select-Object -ExpandProperty FullName } }
'=== done ==='
