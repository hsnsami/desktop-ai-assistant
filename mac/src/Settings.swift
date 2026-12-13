import AppKit
import CoreGraphics
import ServiceManagement
import SwiftUI

// MARK: - Ayarlar: hesaplar, izinler, genel

/// Çekirdeğin `accounts` cevabındaki tek sağlayıcı. loggedIn nil: yerelden bilinemiyor (Gemini).
struct AccountState: Decodable, Identifiable, Equatable {
    let provider: String
    let installed: Bool
    let loggedIn: Bool?
    let installUrl: String?
    /// AI’a Sor aracı Terminal'de resmî betikle kendisi kurabilir (Claude, Gemini).
    let installable: Bool?
    var id: String { provider }
}

@MainActor
final class SettingsModel: ObservableObject {
    static let shared = SettingsModel()

    @Published var accounts: [AccountState] = []
    @Published var checking = false
    /// Bağlan ya da İndir'e basılan, sonucu beklenen sağlayıcılar.
    @Published var pending: Set<String> = []
    /// Yalnızca indirme sayfası açılanlar (ChatGPT): kurulunca beklemek biter, giriş ayrıca yapılır.
    private var downloads: Set<String> = []
    @Published var message = ""
    @Published var screenRecording = CGPreflightScreenCaptureAccess()
    @Published var launchAtLogin = SMAppService.mainApp.status == .enabled
    @Published var shortcuts: [ShortcutState] = []

    struct ShortcutState: Identifiable {
        let keys: String
        let title: String
        let ok: Bool
        var id: String { keys }
    }

    /// Açılıştaki ilk denetim: hiçbir sağlayıcı hazır değilse Ayarlar kendiliğinden açılır.
    var onFirstResult: ((SettingsModel) -> Void)?
    private var poll: Timer?
    private var pollUntil = Date.distantPast

    static let names = ["chatgpt": "ChatGPT", "claude": "Claude", "gemini": "Gemini"]
    static let order = ["chatgpt", "claude", "gemini"]

    /// En az bir sağlayıcı kullanılabilir (Gemini girişi yerelden bilinemediği için kuruluysa sayılır).
    var anyReady: Bool {
        accounts.contains { $0.installed && ($0.loggedIn == true || ($0.loggedIn == nil && $0.provider == "gemini")) }
    }

    var inApplications: Bool {
        let path = Bundle.main.bundleURL.deletingLastPathComponent().path
        return path == "/Applications" || path == NSHomeDirectory() + "/Applications"
    }

    func refresh() {
        checking = true
        Helper.shared.send(["op": "accounts"])
        refreshLocal()
    }

    func refreshLocal() {
        screenRecording = CGPreflightScreenCaptureAccess()
        launchAtLogin = SMAppService.mainApp.status == .enabled
    }

    func update(_ list: [AccountState]) {
        let sorted = list.sorted { (Self.order.firstIndex(of: $0.provider) ?? 9) < (Self.order.firstIndex(of: $1.provider) ?? 9) }
        accounts = sorted
        checking = false
        pending = pending.filter { key in
            guard let state = sorted.first(where: { $0.provider == key }) else { return false }
            if downloads.contains(key) { return !state.installed }
            // Hesap değiştirme: önce çıkışın görülmesi beklenir, yoksa eski girişle "Hazır" deyip hemen biterdi.
            if switching.contains(key) {
                if state.loggedIn == false { switching.remove(key) }
                return true
            }
            // Gemini'nin girişi yerelden bilinemez: kurulunca beklemek biter.
            return !(state.installed && state.loggedIn != false)
        }
        downloads.formIntersection(pending)
        switching.formIntersection(pending)
        if pending.isEmpty { stopPolling() }
        if let first = onFirstResult {
            onFirstResult = nil
            first(self)
        }
    }

    func loginResult(_ event: HelperEvent) {
        guard event.ok == false, let key = event.provider else { return }
        pending.remove(key)
        message = event.error ?? "Giriş başlatılamadı."
    }

    @Published var showHelp = false
    private var switching: Set<String> = []

    func connect(_ key: String, switching: Bool = false) {
        message = ""
        Helper.shared.send(["op": "login", "provider": key, "switch": switching ? "true" : "false"])
        // Kurulu Gemini'nin girişi yerelden bilinemiyor: beklenecek bir sonuç yok.
        guard let state = accounts.first(where: { $0.provider == key }),
              !state.installed || state.loggedIn != nil else { return }
        downloads.remove(key)
        pending.insert(key)
        if switching && state.loggedIn == true { self.switching.insert(key) }
        startPolling()
    }

    func install(_ state: AccountState) {
        guard let text = state.installUrl, let url = URL(string: text), url.scheme == "https" else { return }
        message = ""
        pending.insert(state.provider)
        downloads.insert(state.provider)
        NSWorkspace.shared.open(url)
        startPolling()
    }

    /// Giriş ya da kurulum sürerken durum 4 sn'de bir, en çok 10 dk yenilenir (yalnızca yerel komutlar).
    private func startPolling() {
        pollUntil = Date().addingTimeInterval(600)
        guard poll == nil else { return }
        poll = Timer.scheduledTimer(withTimeInterval: 4, repeats: true) { _ in
            MainActor.assumeIsolated {
                let model = SettingsModel.shared
                if Date() > model.pollUntil {
                    model.pending = []
                    model.stopPolling()
                } else {
                    model.refresh()
                }
            }
        }
    }

    private func stopPolling() {
        poll?.invalidate()
        poll = nil
    }

    func requestScreenRecording() {
        if !CGRequestScreenCaptureAccess() {
            Self.openPrivacy("Privacy_ScreenCapture")
        }
        refreshLocal()
    }

    static func openPrivacy(_ anchor: String) {
        if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?\(anchor)") {
            NSWorkspace.shared.open(url)
        }
    }

    func setLaunchAtLogin(_ on: Bool) {
        do {
            if on { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
            message = ""
        } catch {
            message = inApplications
                ? "Açılışta başlatma ayarlanamadı. Sistem Ayarları › Genel › Giriş Öğeleri’nden ekleyebilirsin."
                : "Önce uygulamayı Uygulamalar klasörüne taşı."
        }
        launchAtLogin = SMAppService.mainApp.status == .enabled
    }

    /// İndirilenler'den (Gatekeeper geçici kopyası) ya da DMG'den çalışıyorsa bir kez taşımayı önerir.
    /// Oradan çalışan uygulama açılışta başlatılamaz ve her açılışta izinleri yeniden isteyebilir.
    func offerMoveIfNeeded() {
        let path = Bundle.main.bundlePath
        guard path.contains("/AppTranslocation/") || path.hasPrefix("/Volumes/") else { return }
        let alert = NSAlert()
        alert.messageText = "AI’a Sor’u Uygulamalar klasörüne taşıyalım mı?"
        alert.informativeText = "Şu an indirme klasöründen ya da disk görüntüsünden çalışıyor. Taşınınca izinler kalıcı olur ve bilgisayar açılınca başlatılabilir."
        alert.addButton(withTitle: "Taşı ve Aç")
        alert.addButton(withTitle: "Şimdi Değil")
        NSApp.activate(ignoringOtherApps: true)
        if alert.runModal() == .alertFirstButtonReturn { moveToApplications() }
    }

    /// Uygulamayı Uygulamalar klasörüne kopyalar, oradan yeniden açar. Eski sürüm varsa Çöp Sepeti'ne gider.
    func moveToApplications() {
        let manager = FileManager.default
        let source = Bundle.main.bundleURL
        var folder = URL(fileURLWithPath: "/Applications", isDirectory: true)
        if !manager.isWritableFile(atPath: folder.path) {
            folder = URL(fileURLWithPath: NSHomeDirectory(), isDirectory: true).appendingPathComponent("Applications")
            try? manager.createDirectory(at: folder, withIntermediateDirectories: true)
        }
        let target = folder.appendingPathComponent(source.lastPathComponent)
        do {
            if manager.fileExists(atPath: target.path) {
                try manager.trashItem(at: target, resultingItemURL: nil)
            }
            try manager.copyItem(at: source, to: target)
        } catch {
            message = "Taşınamadı. Uygulamayı Finder’da Uygulamalar klasörüne sürükleyebilirsin."
            return
        }
        // Kullanıcı uygulamayı zaten açmayı seçti: kopyadaki karantina işareti kalkar, yoksa macOS onu
        // her açılışta yine geçici bir yere kopyalar (App Translocation). LetsMove ile aynı yöntem.
        let clean = Process()
        clean.executableURL = URL(fileURLWithPath: "/usr/bin/xattr")
        clean.arguments = ["-dr", "com.apple.quarantine", target.path]
        try? clean.run()
        clean.waitUntilExit()
        // Bu kopya kapanınca (kısayollar serbest kalınca) yenisi açılır. Yol betiğe gömülmez, argüman olarak gider.
        let relaunch = Process()
        relaunch.executableURL = URL(fileURLWithPath: "/bin/sh")
        relaunch.arguments = ["-c", "sleep 1; /usr/bin/open \"$1\"", "sh", target.path]
        try? relaunch.run()
        NSApp.terminate(nil)
    }
}

struct SettingsView: View {
    @ObservedObject var model = SettingsModel.shared

    var body: some View {
        Form {
            Section {
                HStack(spacing: 14) {
                    Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 52, height: 52)
                        .accessibilityHidden(true)
                    VStack(alignment: .leading, spacing: 3) {
                        Text(model.anyReady ? "Hazırsın" : "Başlamak için bir hesap bağla").font(.headline)
                        Text("Bir metni kopyala (⌘C) ve ⌃⌥A’ya bas. Kopyalamadan basarsan açık sayfayı ya da PDF’i okur. Ekrandan bir alan için ⌃⌥S.")
                            .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                    }
                }
            }

            Section {
                ForEach(model.accounts) { account in accountRow(account) }
                if model.accounts.isEmpty {
                    HStack {
                        ProgressView().controlSize(.small)
                        Text("Hesaplar denetleniyor…").foregroundStyle(.secondary)
                    }
                }
            } header: {
                HStack {
                    Text("Hesaplar")
                    Spacer()
                    Button {
                        model.showHelp.toggle()
                    } label: {
                        Label("Nasıl bağlanır?", systemImage: "questionmark.circle")
                    }
                    .buttonStyle(.borderless)
                    .popover(isPresented: $model.showHelp, arrowEdge: .bottom) { ConnectHelpView() }
                }
            } footer: {
                Text("En az birini bağlaman yeter. Mevcut üyeliğin kullanılır; API anahtarı gerekmez. Kur ya da Bağlan’a basınca bir Terminal penceresi açılır: resmî kurulum ve giriş orada kendiliğinden çalışır, sen yalnızca tarayıcıda hesabınla girersin.")
                    .foregroundStyle(.secondary)
            }

            Section {
                LabeledContent {
                    if model.screenRecording {
                        Label("Açık", systemImage: "checkmark.circle.fill").foregroundStyle(.green)
                    } else {
                        Button("İzin ver…") { model.requestScreenRecording() }
                    }
                } label: {
                    Text("Ekran Kaydı")
                    Text("⌃⌥S ile ekrandan alan sormak için. İsteğe bağlı.").foregroundStyle(.secondary)
                }
                LabeledContent {
                    Button("Ayarları aç…") { SettingsModel.openPrivacy("Privacy_Automation") }
                } label: {
                    Text("Otomasyon")
                    Text("Safari, Chrome ya da PDF’teki sayfayı okumak için. İsteğe bağlı; ilk kullanımda macOS her tarayıcı için bir kez sorar.")
                        .foregroundStyle(.secondary)
                }
                LabeledContent {
                    Text("Sorulunca")
                        .foregroundStyle(.secondary)
                } label: {
                    Text("Dosyalar")
                    Text("İndirilenler ya da Belgeler’deki bir PDF’i okurken macOS o klasör için bir kez sorar.")
                        .foregroundStyle(.secondary)
                }
            } header: {
                Text("İzinler")
            } footer: {
                Text("Hepsi isteğe bağlı; ⌃⌥A ile kopyaladığını sormak hiçbir izin istemez. macOS ekran iznini “Ekran ve Sistem Sesi Kaydı” diye adlandırır ve uyarıda sesten söz eder: AI’a Sor ses kaydetmez, mikrofon kullanmaz, yalnızca seçtiğin alanın görüntüsünü alır.")
                    .foregroundStyle(.secondary)
            }

            Section("Kısayollar") {
                ForEach(model.shortcuts) { shortcut in
                    LabeledContent(shortcut.title) {
                        Text(shortcut.ok ? shortcut.keys : "\(shortcut.keys) · başka uygulama kullanıyor")
                            .foregroundStyle(shortcut.ok ? Color.primary : Color.orange).monospaced()
                    }
                }
            }

            Section("Genel") {
                Toggle("Bilgisayar açılınca başlat", isOn: Binding(
                    get: { model.launchAtLogin }, set: { model.setLaunchAtLogin($0) }))
                if !model.inApplications {
                    LabeledContent {
                        Button("Taşı") { model.moveToApplications() }
                    } label: {
                        Text("Uygulamalar klasörüne taşı")
                        Text("Güncelleme ve açılışta başlatma için önerilir").foregroundStyle(.secondary)
                    }
                }
            }

            if !model.message.isEmpty {
                Label(model.message, systemImage: "exclamationmark.triangle").foregroundStyle(.orange)
            }
        }
        .formStyle(.grouped)
        .frame(width: 460)
        .fixedSize(horizontal: false, vertical: true)
    }

    @ViewBuilder
    private func accountRow(_ account: AccountState) -> some View {
        let name = SettingsModel.names[account.provider] ?? account.provider
        let waiting = model.pending.contains(account.provider)
        LabeledContent {
            HStack(spacing: 8) {
                if waiting { ProgressView().controlSize(.small) }
                if !account.installed {
                    if account.installable == true {
                        Button("Kur ve Bağlan") { model.connect(account.provider) }.buttonStyle(.borderedProminent)
                    } else {
                        Button("İndir…") { model.install(account) }
                    }
                } else if account.loggedIn != true {
                    if account.loggedIn == nil {
                        // Gemini: girişi yerelden bilinemez; Bağlan hem ilk giriş hem hesap değiştirme olur.
                        Button("Bağlan") { model.connect(account.provider, switching: true) }
                            .help("Gerekirse önce çıkar, sonra tarayıcıda hesabınla girersin.")
                    } else {
                        Button("Bağlan") { model.connect(account.provider) }.buttonStyle(.borderedProminent)
                    }
                }
                if account.installed && account.loggedIn == true && !waiting {
                    Button("Hesabı değiştir") { model.connect(account.provider, switching: true) }
                        .help("Önce bu hesaptan çıkar, sonra tarayıcıda başka bir hesapla girersin.")
                }
            }
        } label: {
            HStack(spacing: 8) {
                Circle().fill(color(account)).frame(width: 8, height: 8).accessibilityHidden(true)
                Text(name)
            }
            Text(status(account, waiting: waiting)).foregroundStyle(.secondary)
        }
    }

    private func status(_ account: AccountState, waiting: Bool) -> String {
        if !account.installed {
            if waiting { return "Kurulum bekleniyor…" }
            if account.provider == "chatgpt" { return "ChatGPT Mac uygulaması gerekli" }
            return account.installable == true ? "Kurulu değil · tek tıkla kurulur" : "Kurulu değil"
        }
        switch account.loggedIn {
        case true?: return "Hazır"
        case false?: return waiting ? "Giriş bekleniyor…" : "Giriş gerekli"
        case nil: return "Kurulu · giriş ilk soruda denetlenir"
        }
    }

    private func color(_ account: AccountState) -> Color {
        if !account.installed { return .secondary }
        switch account.loggedIn {
        case true?: return .green
        case false?: return .orange
        case nil: return .blue
        }
    }
}

@MainActor
final class SettingsWindow {
    static let shared = SettingsWindow()
    private var window: NSWindow?
    private let closeWatcher = CloseWatcher()

    /// Ayarlar kapanınca, açıkken gizlenen panel aynı sohbetle geri gelir.
    private final class CloseWatcher: NSObject, NSWindowDelegate {
        func windowWillClose(_ notification: Notification) {
            MainActor.assumeIsolated { AppDelegate.current?.settingsClosed() }
        }
    }

    func show() {
        SettingsModel.shared.refresh()
        if window == nil {
            let host = NSHostingController(rootView: SettingsView())
            host.sizingOptions = [.preferredContentSize]
            let window = NSWindow(contentViewController: host)
            window.title = "AI’a Sor Ayarları"
            window.styleMask = [.titled, .closable]
            window.isReleasedWhenClosed = false
            window.delegate = closeWatcher
            window.center()
            self.window = window
        }
        NSApp.activate(ignoringOtherApps: true)
        window?.makeKeyAndOrderFront(nil)
    }

    /// --settings-snapshot dosya.png: pencerenin içeriğini ekran izni gerektirmeden çizip kaydeder (deneme için).
    func snapshot(to path: String) {
        guard let view = window?.contentView,
              let bitmap = view.bitmapImageRepForCachingDisplay(in: view.bounds) else { return }
        view.cacheDisplay(in: view.bounds, to: bitmap)
        try? bitmap.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: path))
    }
}

/// "Nasıl bağlanır?" açıklaması: hiç bilmeyen biri için adım adım.
struct ConnectHelpView: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Hesap nasıl bağlanır?").font(.headline)
            step("1", "Kullandığın yapay zekânın yanındaki **Kur ve Bağlan** ya da **Bağlan** düğmesine bas.")
            step("2", "Bir Terminal penceresi açılır. Hiçbir şey yazman gerekmez; resmî kurulum kendiliğinden çalışır.")
            step("3", "Tarayıcı açılınca o hizmetteki hesabınla giriş yap ve izin ver.")
            step("4", "Tarayıcıda “başarılı” yazınca Terminal’i kapatabilirsin. Burada durum birkaç saniyede **Hazır** olur.")
            Divider()
            Text("Hangi üyelik?").font(.subheadline.weight(.semibold))
            Text("Claude: Pro ya da Max. ChatGPT: ChatGPT hesabın (Plus ve üstü önerilir). Gemini: Google hesabın. API anahtarı gerekmez, ek ücret yok.")
                .foregroundStyle(.secondary)
            Text("Başka hesaba geçmek için").font(.subheadline.weight(.semibold))
            Text("**Hesabı değiştir**’e bas: önce şimdiki hesaptan çıkılır, sonra tarayıcıda yeni hesabınla girersin.")
                .foregroundStyle(.secondary)
        }
        .fixedSize(horizontal: false, vertical: true)
        .frame(width: 340)
        .padding(16)
    }

    private func step(_ number: String, _ text: LocalizedStringKey) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(number).font(.caption.bold()).frame(width: 18, height: 18)
                .background(Circle().fill(Color.accentColor.opacity(0.2)))
            Text(text).fixedSize(horizontal: false, vertical: true)
        }
    }
}
