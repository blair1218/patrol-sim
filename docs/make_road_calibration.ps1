Add-Type -AssemblyName System.Drawing

$root = Split-Path -Parent $PSScriptRoot
$sourcePath = Join-Path $root "frontend\assets\campus-map-clean.png"
$outputPath = Join-Path $PSScriptRoot "道路校准图.png"
$source = [System.Drawing.Image]::FromFile($sourcePath)
$header = 150
$bitmap = [System.Drawing.Bitmap]::new($source.Width, $source.Height + $header)
$g = [System.Drawing.Graphics]::FromImage($bitmap)
$g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
$g.Clear([System.Drawing.Color]::FromArgb(7, 21, 29))
$g.DrawImage($source, 0, $header, $source.Width, $source.Height)
$sx = $source.Width / 1280.0
$sy = $source.Height / 814.0

$titleFont = [System.Drawing.Font]::new("Microsoft YaHei", 30, [System.Drawing.FontStyle]::Bold)
$textFont = [System.Drawing.Font]::new("Microsoft YaHei", 17)
$labelFont = [System.Drawing.Font]::new("Microsoft YaHei", 15, [System.Drawing.FontStyle]::Bold)
$white = [System.Drawing.Brushes]::White
$muted = [System.Drawing.SolidBrush]::new([System.Drawing.Color]::FromArgb(177, 205, 211))
$g.DrawString("道路校准图｜只用于确认路线，不是最终页面", $titleFont, $white, 38, 20)
$g.DrawString("蓝线 A：南侧短路线（待确认）    橙线 B：北侧备选路线    请指出错误节点或实际拐弯位置", $textFont, $muted, 40, 90)

function Get-Point([double]$x, [double]$y) {
    return [System.Drawing.PointF]::new([single]($x * $sx), [single]($y * $sy + $header))
}

function Draw-Route($points, [System.Drawing.Color]$color, [int]$width) {
    $array = [System.Drawing.PointF[]]::new($points.Count)
    for ($i = 0; $i -lt $points.Count; $i++) {
        $array[$i] = Get-Point $points[$i][0] $points[$i][1]
    }
    $pen = [System.Drawing.Pen]::new([System.Drawing.Color]::FromArgb(220, $color), $width)
    $pen.StartCap = [System.Drawing.Drawing2D.LineCap]::Round
    $pen.EndCap = [System.Drawing.Drawing2D.LineCap]::Round
    $pen.LineJoin = [System.Drawing.Drawing2D.LineJoin]::Round
    $g.DrawLines($pen, $array)
    $pen.Dispose()
}

function Draw-Node([double]$x, [double]$y, [string]$number, [string]$label, [System.Drawing.Color]$color) {
    $p = Get-Point $x $y
    $brush = [System.Drawing.SolidBrush]::new($color)
    $g.FillEllipse($brush, $p.X - 17, $p.Y - 17, 34, 34)
    $g.DrawEllipse([System.Drawing.Pens]::White, $p.X - 17, $p.Y - 17, 34, 34)
    $g.DrawString($number, $labelFont, $white, $p.X - 9, $p.Y - 13)
    $textSize = $g.MeasureString($label, $labelFont)
    $boxBrush = [System.Drawing.SolidBrush]::new([System.Drawing.Color]::FromArgb(215, 5, 28, 38))
    $g.FillRectangle($boxBrush, $p.X + 20, $p.Y - 18, $textSize.Width + 14, 32)
    $g.DrawString($label, $labelFont, $white, $p.X + 27, $p.Y - 15)
    $brush.Dispose()
    $boxBrush.Dispose()
}

$blue = [System.Drawing.Color]::FromArgb(0, 210, 255)
$orange = [System.Drawing.Color]::FromArgb(255, 156, 55)
$purple = [System.Drawing.Color]::FromArgb(161, 98, 255)

# A：南侧短路线，在警务室外围绕行后接知行路。
$routeA = @(
    @(760,770), @(285,770), @(285,650), @(330,610), @(330,315), @(175,315),
    @(330,315), @(330,240), @(160,240), @(330,240), @(330,190), @(295,190)
)
Draw-Route $routeA $blue 8

# B：北侧备选，只画到与海富支路汇合处，避免遮住宿舍支线。
$routeB = @(@(760,770), @(760,680), @(640,680), @(640,390), @(330,390), @(330,315))
Draw-Route $routeB $orange 6

Draw-Node 760 770 "S" "校门（图书馆前）" $purple
Draw-Node 285 770 "1" "南侧路口" $blue
Draw-Node 285 650 "2" "警务室旁路（待确认）" $blue
Draw-Node 330 610 "3" "知行路南口" $blue
Draw-Node 330 315 "4" "海富支路" $blue
Draw-Node 330 240 "5" "海强支路" $blue
Draw-Node 330 190 "6" "海德支路" $blue
Draw-Node 640 680 "7" "景行路南口" $orange
Draw-Node 640 390 "8" "运动场北侧" $orange
Draw-Node 175 315 "富" "海富宿舍" $purple
Draw-Node 160 240 "强" "海强宿舍" $purple
Draw-Node 295 190 "德" "海德宿舍" $purple

# 标出此前发生误踩的建筑区域，便于核对，不作为页面卖点。
$buildingPen = [System.Drawing.Pen]::new([System.Drawing.Color]::FromArgb(235, 70, 70), 4)
$buildingPen.DashStyle = [System.Drawing.Drawing2D.DashStyle]::Dash
$topLeft = Get-Point 285 640
$g.DrawRectangle($buildingPen, $topLeft.X, $topLeft.Y, 120 * $sx, 95 * $sy)
$g.DrawString("警务室建筑区", $labelFont, [System.Drawing.Brushes]::Yellow, $topLeft.X + 120, $topLeft.Y + 95)

$bitmap.Save($outputPath, [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose()
$bitmap.Dispose()
$source.Dispose()
Write-Output $outputPath
