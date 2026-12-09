Add-Type -AssemblyName System.Drawing

$srcDir = "D:\project\chaos\chaos-lib\chaos-ui\public"
$outDir = "D:\project\chaos\chaos-lib\chaos-browser-extension\public\icon"

# Use SVG as source by rendering it via System.Drawing + Svg (not available natively)
# Fallback: use favicon.ico which may already have embedded images
$icoPath = Join-Path $srcDir "favicon.ico"
$sizes = @(16, 32, 48, 96, 128)

# Try loading the icon and saving each size
$icon = [System.Drawing.Icon]::ExtractAssociatedIcon($icoPath)
$img = $icon.ToBitmap()
Write-Host "Loaded image: $($img.Width)x$($img.Height)"

foreach ($size in $sizes) {
    $bmp = New-Object System.Drawing.Bitmap($size, $size)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
    $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::HighQuality
    $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
    $g.DrawImage($img, 0, 0, $size, $size)
    $g.Dispose()
    $outPath = Join-Path $outDir "$size.png"
    $bmp.Save($outPath, [System.Drawing.Imaging.ImageFormat]::Png)
    $bmp.Dispose()
    Write-Host "Saved $outPath"
}

$img.Dispose()
$icon.Dispose()
Write-Host "Done!"
