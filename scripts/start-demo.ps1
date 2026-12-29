<#
Bật toàn bộ hệ thống PBL4 để demo trên laptop Windows (máy A) bằng 1 lệnh, mỗi dịch vụ 1 cửa sổ PowerShell riêng.

  Kiểm tra (không bật gì):        .\scripts\start-demo.ps1 -CheckOnly
  Bật tất cả:                     .\scripts\start-demo.ps1
  Build lại server dù code chưa đổi: .\scripts\start-demo.ps1 -Rebuild
  Thêm luồng stream cũ (demo_web.py, cổng 8002): .\scripts\start-demo.ps1 -EspIp 192.168.1.50   hoặc   -Webcam

Chuẩn demo (người dùng chốt 17/11): dịch vụ Windows MySQL80 cổng 3306 + dịch vụ MongoDB cổng 27017.
KHÔNG dùng bản portable 3307 trong "A. PBL4\demo-env" nữa (dữ liệu khác, tranh cổng 27017).

Thứ tự: MySQL80, MongoDB (đang dừng thì xin quyền admin để bật) -> build Server Go nếu code mới hơn exe
-> Server Go (8080) -> AI server.py (8001) -> Web admin (8000) -> kiểm tường lửa 8080 -> bảng xanh / đỏ.
Dịch vụ nào đã chạy sẵn (cổng đang trả lời) thì không bật lại: chạy script nhiều lần không sao.

Bí mật: script đọc Server\.env để biết cổng DB, nhưng không in giá trị nào. Device key cho demo_web.py lấy từ
biến môi trường PBL4_DEVICE_KEY hoặc -DeviceKey, chỉ truyền qua biến môi trường cho cửa sổ con.

Chạy bị chặn ("running scripts is disabled"): chạy 1 lần   Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
Viết cho Windows PowerShell 5.1. File lưu UTF-8 có BOM để chữ Việt không vỡ.
#>
param(
    [switch]$CheckOnly,           # chỉ kiểm tra, không bật / build gì
    [switch]$Rebuild,             # build lại Server\bin\api.exe dù code chưa đổi
    [switch]$NoWeb,               # không bật web admin (Vite, cổng 8000)
    [switch]$NoElevate,           # MySQL80 / MongoDB đang dừng thì chỉ in lệnh, không bật hộp xin quyền admin
    [string]$EspIp = "",          # luồng stream cũ: IP ESP32-CAM, stream ở http://<EspIp>:81/stream
    [switch]$Webcam,              # luồng stream cũ bằng webcam laptop
    [string]$DeviceKey = "",      # device key cho demo_web.py; trống thì dùng biến môi trường PBL4_DEVICE_KEY
    [switch]$WithPredict          # bỏ từ 17/11 (server.py nay luôn bật); giữ để lệnh cũ trong README không báo lỗi
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$ServerDir = Join-Path $Root "Server"
$AiDir = Join-Path $Root "AI\ai-service"
$WebDir = Join-Path $Root "Web"
$ApiExe = Join-Path $ServerDir "bin\api.exe"
$Started = Get-Date
# Bảng kết quả cuối: mỗi dòng { Part; Ok ($true xanh / $false đỏ / $null vàng); Note }
$Rows = New-Object System.Collections.Generic.List[object]

function Say($text, $color = "Gray") { Write-Host $text -ForegroundColor $color }
function Row($part, $ok, $note) { $Rows.Add([pscustomobject]@{ Part = $part; Ok = $ok; Note = $note }) }

function Read-DotEnv($path) {
    # KEY=VALUE, bỏ dòng trống / comment. Dòng sau ghi đè dòng trước (giống godotenv). Không in giá trị.
    $vars = @{}
    if (-not (Test-Path $path)) { return $vars }
    foreach ($line in Get-Content -Path $path -Encoding UTF8) {
        $t = $line.Trim()
        if ($t -eq "" -or $t.StartsWith("#") -or -not $t.Contains("=")) { continue }
        $i = $t.IndexOf("=")
        $vars[$t.Substring(0, $i).Trim()] = $t.Substring($i + 1).Trim().Trim('"')
    }
    return $vars
}

function Test-Port($hostName, [int]$port) {
    # địa chỉ IPv6 (::1) phải dùng socket IPv6; TcpClient mặc định chỉ IPv4
    $family = if ("$hostName".Contains(":")) { [System.Net.Sockets.AddressFamily]::InterNetworkV6 } else { [System.Net.Sockets.AddressFamily]::InterNetwork }
    $client = New-Object System.Net.Sockets.TcpClient($family)
    try {
        $wait = $client.BeginConnect($hostName, $port, $null, $null)
        if (-not $wait.AsyncWaitHandle.WaitOne(1000)) { return $false }
        $client.EndConnect($wait)
        return $true
    } catch { return $false } finally { $client.Close() }
}

# Cổng trên chính máy này, IPv4 hoặc IPv6: Vite (web admin) chỉ nghe [::1] ("localhost" trên Node mới), không nghe 127.0.0.1
function Test-Local([int]$port) { return (Test-Port "127.0.0.1" $port) -or (Test-Port "::1" $port) }

function Wait-Port([int]$port, [int]$seconds) {
    for ($i = 0; $i -lt $seconds; $i++) {
        if (Test-Local $port) { return $true }
        Start-Sleep -Seconds 1
    }
    return $false
}

function Test-Http($url) {
    try { return (Invoke-WebRequest -Uri $url -UseBasicParsing -TimeoutSec 3).StatusCode -eq 200 } catch { return $false }
}

# IP LAN thật: card có default gateway, bỏ card ảo (VMware, Hyper-V, WSL). Lấy nhầm card ảo thì điện thoại / ESP32 không gọi được.
function Get-Lan {
    $configs = Get-NetIPConfiguration | Where-Object {
        $_.IPv4DefaultGateway -and $_.NetAdapter.Status -eq "Up" -and $_.InterfaceAlias -notmatch "VMware|vEthernet|VirtualBox|WSL|Loopback"
    }
    foreach ($c in $configs) {
        foreach ($a in $c.IPv4Address) {
            $cat = (Get-NetConnectionProfile -InterfaceAlias $c.InterfaceAlias -ErrorAction SilentlyContinue).NetworkCategory
            return @{ Ip = $a.IPAddress; Alias = $c.InterfaceAlias; Category = "$cat" }
        }
    }
    return $null
}

function Start-Window($title, $dir, $command) {
    $script = "`$Host.UI.RawUI.WindowTitle = '$title'; Set-Location -LiteralPath '$dir'; $command"
    Start-Process powershell -WorkingDirectory $dir -ArgumentList "-NoExit", "-Command", $script | Out-Null
    Say "  Đã mở cửa sổ '$title'" "DarkGray"
}

# Tường lửa: có luật Inbound đang bật cho phép cổng 8080 (theo cổng) hoặc cho phép đúng file Server\bin\api.exe.
# Dùng netsh vì Get-NetFirewallPortFilter cần quyền admin trên vài máy. Windows tiếng Anh (netsh in tên trường tiếng Anh).
function Test-Firewall8080($category) {
    $lines = netsh advfirewall firewall show rule name=all dir=in verbose 2>$null
    if ($LASTEXITCODE -ne 0 -or -not $lines) { return $null }
    $rule = @{}
    $found = $false
    foreach ($line in @($lines) + "") {
        if ($line -match "^\s*$" -or $line -match "^Rule Name:") {
            if ($rule.Count -gt 0 -and $rule["Enabled"] -eq "Yes" -and $rule["Action"] -eq "Allow") {
                $portOk = $rule["Protocol"] -match "TCP|Any" -and ($rule["LocalPort"] -split "," | Where-Object { $_.Trim() -eq "8080" -or $_.Trim() -eq "Any" })
                $progOk = $rule["Program"] -and ($rule["Program"] -ieq $ApiExe)
                # luật phải áp cho loại mạng đang dùng (Wi-Fi trường / hotspot thường là Public)
                $profileOk = -not $category -or -not $rule["Profiles"] -or $rule["Profiles"] -match "$category|Any|All"
                if ((($portOk -and -not $rule["Program"]) -or $progOk) -and $profileOk) { $found = $true }
            }
            $rule = @{}
        }
        if ($line -match "^([A-Za-z ]+):\s+(.*)$") { $rule[$Matches[1].Trim()] = $Matches[2].Trim() }
    }
    return $found
}

Say ""
Say "=== PBL4: bật hệ thống demo $(if ($CheckOnly) { '(chỉ kiểm tra)' }) ===" "Cyan"

# ---------- 1. MySQL80 + MongoDB (dịch vụ Windows) ----------
$services = @(
    @{ Name = "MySQL80"; Port = 3306; Part = "MySQL80 (3306)" },
    @{ Name = "MongoDB"; Port = 27017; Part = "MongoDB (27017)" }
)
$stopped = @()
foreach ($s in $services) {
    $svc = Get-Service -Name $s.Name -ErrorAction SilentlyContinue
    if (-not $svc) { Row $s.Part $false "Không có dịch vụ Windows '$($s.Name)' trên máy này"; continue }
    if ($svc.Status -ne "Running") { $stopped += $s.Name }
    if ($svc.StartType -ne "Automatic") {
        Say "  [!] Dịch vụ $($s.Name) đang để $($svc.StartType): khởi động lại máy sẽ không tự bật." "Yellow"
        Say "      Sửa 1 lần (PowerShell 'Run as administrator'): Set-Service $($s.Name) -StartupType Automatic" "Yellow"
    }
}
if ($stopped.Count -gt 0 -and -not $CheckOnly) {
    $cmd = "Start-Service -Name " + ($stopped -join ",")
    if ($NoElevate) {
        Say "  [!] Dịch vụ đang dừng: $($stopped -join ', '). Bật bằng PowerShell 'Run as administrator': $cmd" "Yellow"
    } else {
        Say "  Dịch vụ đang dừng: $($stopped -join ', '). Windows sẽ hỏi quyền admin để bật (bấm Yes)..." "White"
        try { Start-Process powershell -Verb RunAs -Wait -WindowStyle Hidden -ArgumentList "-NoProfile", "-Command", $cmd }
        catch { Say "  [!] Không xin được quyền admin. Tự chạy trong PowerShell 'Run as administrator': $cmd" "Yellow" }
    }
}
foreach ($s in $services) {
    if (-not (Get-Service -Name $s.Name -ErrorAction SilentlyContinue)) { continue }
    $up = if ($CheckOnly) { Test-Port "127.0.0.1" $s.Port } else { Wait-Port $s.Port 20 }
    if ($up) { Row $s.Part $true "đang chạy" }
    else { Row $s.Part $false "chưa chạy. PowerShell 'Run as administrator': Start-Service $($s.Name)" }
}

# ---------- 2. cấu hình (không in giá trị) ----------
$configReadable = $true
try {
    $cfg = Read-DotEnv (Join-Path $ServerDir ".env")
} catch [System.UnauthorizedAccessException] {
    if (-not $CheckOnly) { throw }
    $configReadable = $false
}
$configOk = $true
if (-not $configReadable) {
    Row "Server\.env" $null "không có quyền đọc trong lượt kiểm này"
    $configOk = $false
} elseif ($cfg.Count -eq 0) {
    Row "Server\.env" $false "Thiếu file: chép Server\.env.example thành Server\.env rồi điền"
    $configOk = $false
} else {
    $dbPort = if ($cfg["DB_PORT"]) { $cfg["DB_PORT"] } else { "3306" }
    $mongoOk = -not $cfg["MONGO_URI"] -or $cfg["MONGO_URI"] -match "^mongodb(\+srv)?://(?:[^@/]+@)?(localhost|127\.0\.0\.1)(:27017)?([/?,]|$)"
    if ($dbPort -ne "3306") {
        Row "Server\.env" $false "DB_PORT trong .env khác 3306 (MySQL80 nghe 3306): sửa dòng DB_PORT thành 3306"
        $configOk = $false
    } elseif (-not $mongoOk) {
        Row "Server\.env" $null "MONGO_URI không trỏ localhost:27017 (dịch vụ MongoDB máy này): kiểm lại nếu server báo lỗi Mongo"
    } elseif (-not $cfg["R2_BUCKET"] -and -not $cfg["UPLOAD_DIR"]) {
        Row "Server\.env" $false "Chưa có nơi lưu ảnh: đặt R2_* hoặc UPLOAD_DIR"
        $configOk = $false
    } elseif (-not $cfg["R2_BUCKET"] -and $cfg["UPLOAD_PUBLIC_URL"] -match "localhost|127\.0\.0\.1") {
        Row "Server\.env" $null "UPLOAD_PUBLIC_URL là localhost: điện thoại không mở được ảnh (đổi thành http://<IP LAN>:8080/uploads)"
    } else {
        Row "Server\.env" $true "DB 3306, Mongo localhost, nơi lưu ảnh đã đặt"
    }
}
$model = Join-Path $AiDir "model\food30.onnx"
if (-not (Test-Path $model)) { Say "  [!] Thiếu AI\ai-service\model\food30.onnx: server.py sẽ không đoán được món (xin file từ người phụ trách AI)." "Yellow" }

$dataDir = Join-Path $AiDir "data"
if ($env:AI_DATA_DIR) {
    $dataDir = if ([IO.Path]::IsPathRooted($env:AI_DATA_DIR)) { $env:AI_DATA_DIR } else { Join-Path $AiDir $env:AI_DATA_DIR }
}
$missing = @("backbone.onnx", "head.npz" | Where-Object { -not (Test-Path -LiteralPath (Join-Path $AiDir "model\$_") -PathType Leaf) })
if ($missing.Count) { Row "Model train" $null "Thiếu $($missing -join ', ') trong model\: chưa train thêm món được" }
else { Row "Model train" $true "có backbone.onnx và head.npz" }

if (Test-Path -LiteralPath (Join-Path $dataDir "base\base_features.npz") -PathType Leaf) {
    Row "Đặc trưng 30 món" $true "có base\base_features.npz"
} else {
    Row "Đặc trưng 30 món" $null "Thiếu base\base_features.npz: train sẽ báo thiếu đặc trưng 30 món gốc"
}

$modelsDir = Join-Path $dataDir "models"
$currentFile = Join-Path $modelsDir "current.json"
if (Test-Path -LiteralPath $currentFile -PathType Leaf) {
    try {
        $version = (Get-Content -Raw -Encoding UTF8 -LiteralPath $currentFile | ConvertFrom-Json).version
        if ("$version" -match '^[1-9][0-9]*$' -and (Test-Path -LiteralPath (Join-Path $modelsDir "v$version\head.npz") -PathType Leaf)) {
            Row "Version model" $true "v$version (theo models\current.json)"
        } else {
            Row "Version model" $null "current.json trỏ tới version không hợp lệ. Kiểm tra Model đang dùng trên /training/."
        }
    } catch {
        Row "Version model" $null "Không đọc được models\current.json. Kiểm tra Model đang dùng trên /training/."
    }
} else {
    Row "Version model" $null "Chưa có models\current.json để xác định version"
}

# ---------- 3. Server Go: build exe khi code mới hơn ----------
$goReady = Test-Http "http://127.0.0.1:8080/health"
if ($goReady) {
    Row "Server Go (8080)" $true "đã chạy sẵn, không bật lại (code mới thì tắt cửa sổ 'PBL4 Server Go' rồi chạy lại script)"
} elseif ($CheckOnly) {
    $note = if (Test-Local 8080) { "cổng 8080 bị chương trình khác chiếm" } else { "chưa chạy" }
    Row "Server Go (8080)" $false $note
} elseif (Test-Local 8080) {
    Row "Server Go (8080)" $false "cổng 8080 bị chương trình khác chiếm nhưng /health không trả lời: tắt chương trình đó rồi chạy lại"
} elseif (-not $configOk) {
    Row "Server Go (8080)" $false "không bật vì Server\.env chưa đúng (dòng trên)"
} else {
    $needBuild = $Rebuild -or -not (Test-Path $ApiExe)
    if (-not $needBuild) {
        $exeTime = (Get-Item $ApiExe).LastWriteTime
        $newer = Get-ChildItem -Path $ServerDir -Recurse -File -Include *.go, go.mod, go.sum |
            Where-Object { $_.FullName -notmatch "\\bin\\" -and $_.LastWriteTime -gt $exeTime } | Select-Object -First 1
        $needBuild = [bool]$newer
    }
    $buildOk = $true
    if ($needBuild) {
        if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
            $buildOk = Test-Path $ApiExe
            Say "  [!] Không có lệnh go: $(if ($buildOk) { 'dùng exe cũ' } else { 'không build được server' })" "Yellow"
        } else {
            Say "  Build Server Go -> Server\bin\api.exe (code mới hơn exe, khoảng 30-60 giây)..." "White"
            Push-Location $ServerDir
            try { & go build -o $ApiExe ./cmd/api; $buildOk = ($LASTEXITCODE -eq 0) } finally { Pop-Location }
            if (-not $buildOk) { Say "  [X] go build lỗi (xem dòng đỏ phía trên)" "Red" }
        }
    }
    if ($buildOk) {
        # chạy trong thư mục Server để exe đọc Server\.env
        Start-Window "PBL4 Server Go" $ServerDir "& '$ApiExe'"
        $ok = $false
        for ($i = 0; $i -lt 60 -and -not $ok; $i++) { Start-Sleep -Seconds 1; $ok = Test-Http "http://127.0.0.1:8080/health" }
        if ($ok) { Row "Server Go (8080)" $true "đã bật$(if ($needBuild) { ' (vừa build lại)' })" }
        else { Row "Server Go (8080)" $false "sau 60 giây chưa trả lời /health: xem lỗi trong cửa sổ 'PBL4 Server Go'" }
    } else {
        Row "Server Go (8080)" $false "build lỗi"
    }
}

# ---------- 4. AI server.py (Go gọi khi quét điện thoại, scan-start, khung camera, ảnh tải lên) ----------
if (Test-Http "http://127.0.0.1:8001/health") {
    Row "AI server.py (8001)" $true "đã chạy sẵn, không bật lại (code mới thì tắt cửa sổ 'PBL4 AI server.py' rồi chạy lại script)"
} elseif ($CheckOnly) {
    Row "AI server.py (8001)" $false "chưa chạy"
} elseif (Test-Local 8001) {
    Row "AI server.py (8001)" $false "cổng 8001 bị chương trình khác chiếm"
} elseif (-not (Get-Command python -ErrorAction SilentlyContinue)) {
    Row "AI server.py (8001)" $false "không có lệnh python trong PATH"
} else {
    Start-Window "PBL4 AI server.py" $AiDir "python -X utf8 server.py --host 127.0.0.1"
    $ok = $false
    for ($i = 0; $i -lt 45 -and -not $ok; $i++) { Start-Sleep -Seconds 1; $ok = Test-Http "http://127.0.0.1:8001/health" }
    if ($ok) { Row "AI server.py (8001)" $true "đã bật" }
    else { Row "AI server.py (8001)" $false "sau 45 giây chưa trả lời /health: xem cửa sổ 'PBL4 AI server.py' (thiếu model? thiếu thư viện?)" }
}

# ---------- 5. Web admin ----------
if (-not $NoWeb) {
    if (Test-Local 8000) {
        Row "Web admin (8000)" $true "đã chạy sẵn"
    } elseif ($CheckOnly) {
        Row "Web admin (8000)" $false "chưa chạy"
    } elseif (-not (Get-Command npm -ErrorAction SilentlyContinue)) {
        Row "Web admin (8000)" $false "không có lệnh npm (hoặc chạy với -NoWeb)"
    } elseif (-not (Test-Path (Join-Path $WebDir "node_modules"))) {
        Row "Web admin (8000)" $false "Web chưa cài thư viện: cd Web; npm install"
    } else {
        Start-Window "PBL4 Web admin" $WebDir "npm run dev"
        if (Wait-Port 8000 40) { Row "Web admin (8000)" $true "đã bật" }
        else { Row "Web admin (8000)" $false "sau 40 giây chưa mở cổng 8000: xem cửa sổ 'PBL4 Web admin'" }
    }
}

# ---------- 6. luồng stream cũ (tuỳ chọn) ----------
if ($EspIp -or $Webcam) {
    if (-not $DeviceKey) { $DeviceKey = $env:PBL4_DEVICE_KEY }
    $source = if ($Webcam) { "0" } else { "http://${EspIp}:81/stream" }
    if ($Webcam -or (Test-Port $EspIp 81)) {
        if ($CheckOnly) { Row "demo_web.py (8002)" $true "nguồn video trả lời" }
        elseif (Test-Local 8002) { Row "demo_web.py (8002)" $true "đã chạy sẵn" }
        else {
            $env:PBL4_DEVICE_KEY = $DeviceKey
            $env:PBL4_GO_URL = "http://127.0.0.1:8080"
            Start-Window "PBL4 AI demo_web.py" $AiDir "python -X utf8 demo_web.py --source $source --open"
            $note = if ($DeviceKey) { "đã bật (có device key, không hiển thị)" } else { "đã bật nhưng KHÔNG có device key: chỉ nhận diện, không lưu DB" }
            Row "demo_web.py (8002)" $(if ($DeviceKey) { $true } else { $null }) $note
        }
    } else {
        Row "demo_web.py (8002)" $false "không kết nối được $source (ESP32 chưa bật, khác Wi-Fi, sai IP)"
    }
}

# ---------- 7. mạng + tường lửa ----------
$lan = Get-Lan
if ($lan) {
    Row "Mạng" $true "IP LAN $($lan.Ip) ($($lan.Alias), mạng $($lan.Category))"
} else {
    Row "Mạng" $false "không thấy card mạng có gateway: kết nối Wi-Fi rồi chạy lại"
}
$fw = Test-Firewall8080 $(if ($lan) { $lan.Category } else { "" })
$fwCmd = "New-NetFirewallRule -DisplayName 'PBL4 Server 8080' -Direction Inbound -Protocol TCP -LocalPort 8080 -Action Allow -Profile Any"
if ($fw -eq $true) { Row "Tường lửa 8080" $true "có luật cho phép vào cổng 8080 / api.exe" }
elseif ($fw -eq $false) { Row "Tường lửa 8080" $false "chưa mở: điện thoại / kiosk không gọi được server. PowerShell 'Run as administrator': $fwCmd" }
else { Row "Tường lửa 8080" $null "không đọc được luật tường lửa; nếu điện thoại không vào được: $fwCmd" }

# ---------- 8. bảng kết quả ----------
Say ""
Say "=== Kết quả ($([int]((Get-Date) - $Started).TotalSeconds) giây) ===" "Cyan"
foreach ($r in $Rows) {
    $mark, $color = if ($r.Ok -eq $true) { "[OK]", "Green" } elseif ($r.Ok -eq $false) { "[X] ", "Red" } else { "[!] ", "Yellow" }
    Say ("  {0} {1,-20} {2}" -f $mark, $r.Part, $r.Note) $color
}
Say "  Cắm sạc laptop khi thêm ảnh huấn luyện. Chạy bằng pin có thể chậm hơn 2–3 lần." "Cyan"
if ($lan) {
    Say ""
    Say "  App Android (Mobile\local.properties): API_URL=http://$($lan.Ip):8080" "White"
    Say "  Kiosk / ESP32 (SERVER_URL trong secrets.h): http://$($lan.Ip):8080" "White"
    # Vite chỉ nghe localhost và server chỉ cho CORS từ http://localhost:8000: web admin chỉ mở trên chính laptop này
    if (-not $NoWeb) { Say "  Web admin: http://localhost:8000 (chỉ mở trên laptop này)" "White" }
}
Say ""
$bad = @($Rows | Where-Object { $_.Ok -eq $false }).Count
if ($bad -gt 0) {
    Say "Còn $bad dòng đỏ: sửa theo hướng dẫn trên dòng đó rồi chạy lại script (dịch vụ đã chạy sẽ không bị bật lại)." "Red"
    exit 1
}
if ($CheckOnly) { Say "Kiểm tra xong. Bỏ -CheckOnly để bật các dịch vụ." "Green" }
else { Say "Sẵn sàng demo. Tắt từng dịch vụ: bấm vào cửa sổ 'PBL4 ...' rồi Ctrl+C." "Green" }
exit 0
