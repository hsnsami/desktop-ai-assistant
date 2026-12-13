package account

import "strings"

// psQuote: PowerShell tek tırnaklı dize (” kaçışı; içinde değişken açılmaz).
func psQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "''") + "'"
}

// PowerShellScript: Windows'ta görünür PowerShell penceresinde çalışan betik. Araç yoksa önce resmî
// kurulum betiği ayrı bir PowerShell sürecinde çalışır (betik "exit" derse bu pencere kapanmasın diye),
// sonra aynı pencerede resmî giriş komutu. İçerik sabit; yalnızca bizim bulduğumuz araç yolu girer.
// Dosya UTF-8 BOM ile yazılır: Windows PowerShell 5.1 BOM'suz dosyayı ANSI sayar, Türkçe bozulur.
func PowerShellScript(key, tool string, switching bool) string {
	installer := windowsInstallers[key]
	var b strings.Builder
	b.WriteString("\uFEFF")
	b.WriteString("$ErrorActionPreference = 'Continue'\r\n")
	b.WriteString("[Console]::OutputEncoding = [Text.Encoding]::UTF8\r\n")
	b.WriteString("$Host.UI.RawUI.WindowTitle = " + psQuote("AI’a Sor · "+installer.name) + "\r\n")
	b.WriteString("[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12\r\n")
	b.WriteString("function Finish($text) { Write-Host ''; Write-Host $text; Write-Host ''; Read-Host 'Kapatmak için Enter’a bas' | Out-Null; exit }\r\n")
	if tool != "" {
		b.WriteString("$tool = " + psQuote(tool) + "\r\n")
	} else {
		b.WriteString("$tool = \"" + installer.tool + "\"\r\n")
		b.WriteString("Write-Host " + psQuote("AI’a Sor: "+installer.name+" resmî kurulum betiğiyle kuruluyor ("+installer.url+").") + "\r\n")
		b.WriteString("Write-Host ''\r\n")
		b.WriteString("& \"$env:SystemRoot\\System32\\WindowsPowerShell\\v1.0\\powershell.exe\" -NoLogo -NoProfile -ExecutionPolicy Bypass -Command " +
			psQuote("[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12; irm "+installer.url+" | iex") + "\r\n")
		b.WriteString("if (-not (Test-Path -LiteralPath $tool)) { Finish 'Kurulum tamamlanamadı. İnternet bağlantını denetleyip AI’a Sor ayarlarından yeniden dene.' }\r\n")
		b.WriteString("Write-Host ''\r\n")
	}
	if switching {
		b.WriteString("Write-Host 'AI’a Sor: önce şimdiki hesaptan çıkılıyor.'\r\n")
		b.WriteString("& $tool")
		for _, argument := range logoutArguments[key] {
			b.WriteString(" " + psQuote(argument))
		}
		b.WriteString("\r\nif ($LASTEXITCODE -ne 0) { Write-Host 'Uyarı: çıkış doğrulanamadı. Tarayıcıda yeni hesabı seçtiğinden emin ol.' }\r\n")
		b.WriteString("Write-Host ''\r\n")
	}
	b.WriteString("Write-Host 'AI’a Sor: tarayıcı açılınca hesabınla giriş yap.'\r\n")
	b.WriteString("Write-Host ''\r\n")
	b.WriteString("& $tool")
	for _, argument := range loginArguments[key] {
		b.WriteString(" " + psQuote(argument))
	}
	b.WriteString("\r\n")
	b.WriteString("Finish 'Bitti. Bu pencereyi kapatıp AI’a Sor’a dönebilirsin.'\r\n")
	return b.String()
}
