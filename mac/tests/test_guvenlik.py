#!/usr/bin/env python3
"""AI'a Sor güvenlik testleri (ağsız; gerçek sağlayıcıya istek atmaz).

Çalıştır:  python3 mac/tests/test_guvenlik.py
Go çekirdeğine karşı:  AIA_SOR_CORE=core/dist/aiasor-core python3 mac/tests/test_guvenlik.py
Uygulama derlenmişse (mac/dist) Swift tarafı da denenir; derlenmemişse o bölüm atlanır.

Sabitlenenler:
1. Bağlantı takibi ve indirmeler yalnızca http/https ve genel internet adresleri açar; yerel ve özel
   ağ adresleri, DNS çözümünden sonra ve her yönlendirmede de engellenir (Python ve Swift).
2. Sağlayıcılar yalnızca sunucu tarafı web aramasıyla başlatılır; komut, dosya ve bu Mac'te çalışan
   araç izinleri reddedilir (sahte sağlayıcılarla).
3. AppleScript'e dışarıdan gelen metin gömülmez; geçici klasörler yalnızca kullanıcıya açık (0700).
"""
import http.server
import importlib.util
import json
import os
import re
import shutil
import socketserver
import stat
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path

TESTS = Path(__file__).resolve().parent
MAC = TESTS.parent
HELPER = MAC / "src/helper.py"
PANEL = MAC / "src/Panel.swift"
FAKE = TESTS / "fake"
APP_BINARY = MAC / "dist/AI’a Sor.app/Contents/MacOS/AIaSor"
# Arka uç: varsayılan helper.py; AIA_SOR_CORE verilirse Go çekirdeği (aiasor-core).
CORE = os.environ.get("AIA_SOR_CORE", "")
BACKEND = [CORE] if CORE else [sys.executable, str(HELPER)]


def load_helper():
    spec = importlib.util.spec_from_file_location("aia_helper", HELPER)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


H = load_helper()

# (adres, açılmalı mı)
HOSTS = [
    ("example.com", True), ("8.8.8.8", True), ("172.32.0.1", True), ("[2606:4700:4700::1111]", True),
    ("localhost", False), ("LOCALHOST.", False), ("foo.local", False), ("yazici.lan", False), ("x.home.arpa", False),
    ("router", False), ("127.0.0.1", False), ("127.1", False), ("2130706433", False), ("0.0.0.0", False),
    ("10.0.0.1", False), ("172.16.5.5", False), ("172.31.255.255", False), ("192.168.1.1", False),
    ("169.254.169.254", False), ("100.64.0.1", False), ("224.0.0.1", False), ("255.255.255.255", False),
    ("[::1]", False), ("[::]", False), ("[fe80::1]", False), ("[fd00::1]", False), ("[fc00::1]", False),
    ("[ff02::1]", False), ("[::ffff:127.0.0.1]", False), ("[::ffff:192.168.0.1]", False),
    ("[64:ff9b::7f00:1]", False), ("[2002:c0a8:101::]", False),
]


class Handler(http.server.BaseHTTPRequestHandler):
    hits = []

    def do_GET(self):
        Handler.hits.append(self.path)
        port = self.server.server_address[1]
        targets = {"/yerel": f"http://localhost:{port}/gizli", "/ozel": "http://10.255.255.1/gizli",
                   "/dosya": "file:///etc/hosts", "/baska-port": "http://127.0.0.1:9/gizli",
                   "/ipv6": f"http://[::1]:{port}/gizli"}
        if self.path in targets:
            self.send_response(302)
            self.send_header("Location", targets[self.path])
            self.end_headers()
            return
        body = b"<html><head><title>Tamam</title></head><body><p>merhaba</p></body></html>"
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


class LocalServer:
    def __enter__(self):
        Handler.hits = []
        self.server = socketserver.ThreadingTCPServer(("127.0.0.1", 0), Handler)
        self.server.daemon_threads = True
        self.port = self.server.server_address[1]
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        return self

    def __exit__(self, *_):
        self.server.shutdown()
        self.server.server_close()


@unittest.skipIf(CORE, "Go çekirdeği deneniyor (CoreGuard)")
class PythonGuard(unittest.TestCase):
    def test_hosts(self):
        for host, expected in HOSTS:
            with self.subTest(host=host):
                self.assertEqual(H.public_host(host.strip("[]")), expected)

    def test_schemes_and_local_addresses(self):
        for url in ("file:///etc/hosts", "ftp://example.com/", "data:text/plain,x", "http://127.0.0.1:9/",
                    "http://[::1]/", "http://169.254.169.254/latest/meta-data/", "http://router/",
                    "http://0x7f.0.0.1/", "http://localtest.me/"):
            with self.subTest(url=url):
                self.assertIn("Sayfa açılmadı", H.fetch_page(url)["text"])

    def test_dns_result_checked(self):
        # Ad genel görünür ama DNS yerel adres döndürür: bağlanmadan engellenir.
        original = H.socket.getaddrinfo
        H.socket.getaddrinfo = lambda *a, **k: [(2, 1, 6, "", ("192.168.1.1", 80))]
        try:
            with self.assertRaises(H.Blocked):
                H.safe_connection(("ornek.example", 80), 1)
        finally:
            H.socket.getaddrinfo = original

    def test_redirects(self):
        # Test sunucusu 127.0.0.1'de: yalnızca ona izin verilir, yönlendirilen yerler denetlenir.
        public_host, public_address = H.public_host, H.public_address
        H.public_host = lambda host: host == "127.0.0.1" or public_host(host)
        H.public_address = lambda address: address == "127.0.0.1" or public_address(address)
        try:
            with LocalServer() as server:
                base = f"http://127.0.0.1:{server.port}"
                self.assertEqual(H.fetch_page(base + "/tamam")["title"], "Tamam")
                for path in ("/yerel", "/ozel", "/ipv6"):
                    with self.subTest(path=path):
                        self.assertIn("Sayfa açılmadı", H.fetch_page(base + path)["text"])
                # file:// yönlendirmesini urllib hiç izlemez (yalnızca http/https/ftp); ftp işleyicisi de yok.
                self.assertTrue(H.fetch_page(base + "/dosya")["text"].startswith("(Sayfa açıl"))
                self.assertNotIn("/gizli", Handler.hits)
        finally:
            H.public_host, H.public_address = public_host, public_address


@unittest.skipUnless(APP_BINARY.is_file(), "uygulama derlenmemiş (zsh mac/scripts/build.command)")
class SwiftGuard(unittest.TestCase):
    def run_app(self, *args):
        return subprocess.run([str(APP_BINARY), *args], capture_output=True, text=True, timeout=30).stdout

    def test_hosts(self):
        urls = [f"http://{host}/" for host, _ in HOSTS] + ["file:///etc/hosts", "ftp://example.com/",
                                                           "http://0x7f.0.0.1/", "http://localtest.me/"]
        expected = [ok for _, ok in HOSTS] + [False] * 4
        lines = self.run_app("--net-check", *urls).splitlines()
        self.assertEqual(len(lines), len(urls))
        for line, url, ok in zip(lines, urls, expected):
            with self.subTest(url=url):
                self.assertEqual(line, f"{'izin' if ok else 'engel'} {url}")

    def test_redirects(self):
        with LocalServer() as server:
            origin = f"127.0.0.1:{server.port}"
            base = f"http://{origin}"
            self.assertTrue(self.run_app("--net-fetch", base + "/tamam", "--test-origin", origin).startswith("indi"))
            for path in ("/yerel", "/ozel", "/dosya", "/baska-port", "/ipv6"):
                with self.subTest(path=path):
                    self.assertTrue(self.run_app("--net-fetch", base + path, "--test-origin", origin).startswith("engel"))
            # Test izni olmadan yerel sunucunun kendisi de açılmaz.
            self.assertTrue(self.run_app("--net-fetch", base + "/tamam").startswith("engel"))
            self.assertNotIn("/gizli", Handler.hits)


@unittest.skipUnless(CORE, "AIA_SOR_CORE verilmedi")
class CoreGuard(unittest.TestCase):
    """Go çekirdeğinin güvenli indiricisi (Swift ile aynı test komutları; DNS'siz ad denetimi)."""

    def run_core(self, *args):
        return subprocess.run([CORE, *args], capture_output=True, text=True, timeout=60).stdout

    def test_hosts(self):
        urls = [f"http://{host}/" for host, _ in HOSTS] + ["file:///etc/hosts", "ftp://example.com/",
                                                           "data:text/plain,x", "http://0x7f.0.0.1/"]
        expected = [ok for _, ok in HOSTS] + [False] * 4
        lines = self.run_core("--net-check", *urls).splitlines()
        self.assertEqual(len(lines), len(urls))
        for line, url, ok in zip(lines, urls, expected):
            with self.subTest(url=url):
                self.assertEqual(line, f"{'izin' if ok else 'engel'} {url}")

    def test_local_addresses(self):
        for url in ("file:///etc/hosts", "http://127.0.0.1:9/", "http://[::1]/", "http://router/",
                    "http://169.254.169.254/latest/meta-data/", "http://0x7f.0.0.1/"):
            with self.subTest(url=url):
                self.assertIn("Sayfa açılmadı", self.run_core("--net-fetch", url))

    def test_redirects(self):
        with LocalServer() as server:
            origin = f"127.0.0.1:{server.port}"
            base = f"http://{origin}"
            self.assertTrue(self.run_core("--net-fetch", base + "/tamam", "--test-origin", origin).startswith("indi"))
            self.assertIn('"title":"Tamam"', self.run_core("--net-fetch", base + "/tamam", "--test-origin", origin))
            for path in ("/yerel", "/ozel", "/dosya", "/baska-port", "/ipv6"):
                with self.subTest(path=path):
                    self.assertTrue(self.run_core("--net-fetch", base + path, "--test-origin", origin).startswith("engel"))
            self.assertTrue(self.run_core("--net-fetch", base + "/tamam").startswith("engel"))
            self.assertNotIn("/gizli", Handler.hits)


@unittest.skipUnless(CORE, "AIA_SOR_CORE verilmedi")
class CoreAccounts(unittest.TestCase):
    """accounts isteği yalnızca yerel komutlarla bakar (sahte araçlar; yapay zekâ isteği yok)."""

    def test_accounts(self):
        temp = Path(tempfile.mkdtemp(prefix="aia-sor-test-"))
        env = {**os.environ, "AIA_SOR_CACHE": str(temp / "cache"), "TMPDIR": str(temp),
               "AIA_SOR_CLAUDE": str(FAKE / "fake_claude.py"), "AIA_SOR_CODEX": str(FAKE / "fake_codex.py"),
               "AIA_SOR_AGY": str(FAKE / "fake_agy.py")}
        try:
            result = subprocess.run([CORE], input='{"op":"accounts"}\n', capture_output=True, text=True,
                                    env=env, timeout=30)
            events = [json.loads(line) for line in result.stdout.splitlines()]
            accounts = next(e for e in events if e["type"] == "accounts")
            self.assertEqual(accounts["v"], 1)
            info = {a["provider"]: a for a in accounts["accounts"]}
            self.assertEqual(set(info), {"chatgpt", "claude", "gemini"})
            self.assertTrue(all(a["installed"] for a in info.values()))
            self.assertIs(info["claude"]["loggedIn"], True)
            self.assertIs(info["chatgpt"]["loggedIn"], False)  # sahte codex "Logged in" yazmaz
            self.assertIsNone(info["gemini"]["loggedIn"])
            self.assertTrue(all(a["installUrl"].startswith("https://") for a in info.values()))
        finally:
            shutil.rmtree(temp, ignore_errors=True)


class ProviderTools(unittest.TestCase):
    """Sahte sağlayıcılar araç izni ister; AI'a Sor hepsini reddetmeli ve yalnızca web aramasını açmalı."""

    @classmethod
    def setUpClass(cls):
        cls.cache = Path(tempfile.mkdtemp(prefix="aia-sor-test-"))
        cls.tmp = cls.cache / "tmp"
        cls.tmp.mkdir()
        cls.log = FAKE / "calls.log"
        if cls.log.exists():
            cls.log.unlink()
        env = {**os.environ, "AIA_SOR_CACHE": str(cls.cache / "cache"),
               "AIA_SOR_CLAUDE": str(FAKE / "fake_claude.py"), "AIA_SOR_CODEX": str(FAKE / "fake_codex.py"),
               "AIA_SOR_AGY": str(FAKE / "fake_agy.py"), "TMPDIR": str(cls.tmp)}
        cls.process = subprocess.Popen(BACKEND, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                       stderr=subprocess.DEVNULL, text=True, env=env)
        cls.events = []
        cls.lock = threading.Condition()

        def read():
            for line in cls.process.stdout:
                with cls.lock:
                    cls.events.append(json.loads(line))
                    cls.lock.notify_all()
        threading.Thread(target=read, daemon=True).start()
        cls.wait(lambda e: e["type"] == "ready", 15)
        cls.answers = {}
        for number, provider in enumerate(("claude", "chatgpt", "gemini")):
            request = f"r{number}"
            cls.send({"op": "ask", "id": request, "conv": f"c{number}", "provider": provider, "model": "",
                      "effort": "", "source": "Deneme metni.", "image": "", "question": "ARAC-DENE nedir?",
                      "history": ""})
            cls.answers[provider] = cls.wait(lambda e, r=request: e.get("id") == r and e["type"] in ("done", "error"), 60)
        time.sleep(0.5)  # izin yanıtlarının kayda düşmesi için
        cls.calls = cls.log.read_text(encoding="utf-8").splitlines() if cls.log.exists() else []

    @classmethod
    def tearDownClass(cls):
        try:
            cls.process.stdin.close()
            cls.process.wait(timeout=15)
        except Exception:
            cls.process.kill()
        shutil.rmtree(cls.cache, ignore_errors=True)

    @classmethod
    def send(cls, message):
        cls.process.stdin.write(json.dumps(message, ensure_ascii=False) + "\n")
        cls.process.stdin.flush()

    @classmethod
    def wait(cls, predicate, timeout):
        end = time.monotonic() + timeout
        with cls.lock:
            while True:
                found = next((e for e in cls.events if predicate(e)), None)
                if found or time.monotonic() > end:
                    return found
                cls.lock.wait(0.2)

    def lines(self, prefix):
        return [line[len(prefix):].strip() for line in self.calls if line.startswith(prefix)]

    def test_answers_arrive(self):
        for provider, event in self.answers.items():
            with self.subTest(provider=provider):
                self.assertIsNotNone(event)
                self.assertEqual(event["type"], "done", event)

    def test_claude_only_web_search(self):
        launches = [json.loads(line) for line in self.lines("claude ")]
        self.assertTrue(launches)
        for args in launches:
            joined = " ".join(args)
            self.assertIn("--tools WebSearch", joined)
            self.assertIn("--allowedTools WebSearch", joined)
            self.assertIn("--strict-mcp-config", args)
            self.assertIn('{"mcpServers":{}}', args)
            self.assertIn("--safe-mode", args)
            for flag in ("--dangerously-skip-permissions", "--permission-mode", "--add-dir", "--allow-dangerously"):
                self.assertFalse(any(a.startswith(flag) for a in args), flag)
        replies = self.lines("claude> izin-yaniti")
        self.assertTrue(replies)
        for reply in replies:
            self.assertEqual(json.loads(reply)["response"]["response"]["behavior"], "deny")

    def test_codex_only_web_search(self):
        launches = [json.loads(line[len("codex "):]) for line in self.calls if line.startswith("codex [")]
        self.assertTrue(launches)
        for args in launches:
            self.assertIn('web_search="live"', args)
            for feature in ("shell_tool", "apps", "plugins", "browser_use", "computer_use", "in_app_browser"):
                self.assertIn(feature, [args[i + 1] for i, a in enumerate(args[:-1]) if a == "--disable"])
        security = [line for line in self.calls if line.startswith("codex< guvenlik")]
        thread = [json.loads(line.split(" ", 3)[3]) for line in security if " thread/start " in line]
        turn = [json.loads(line.split(" ", 3)[3]) for line in security if " turn/start " in line]
        self.assertTrue(thread and turn)
        for params in thread:
            self.assertEqual(params["approvalPolicy"], "never")
            self.assertEqual(params["sandbox"], "read-only")
            self.assertEqual(params["config"], {"web_search": "live"})
        for params in turn:
            self.assertEqual(params["approvalPolicy"], "never")
            self.assertEqual(params["sandboxPolicy"], {"type": "readOnly", "networkAccess": False})
        replies = {json.loads(r)["id"]: json.loads(r) for r in self.lines("codex> izin-yaniti")}
        self.assertEqual(replies[9000]["result"], {"decision": "decline"})
        self.assertEqual(replies[9001]["result"], {"decision": "decline"})
        self.assertIn("denied", replies[9002]["result"]["decision"])
        self.assertIn("denied", replies[9003]["result"]["decision"])
        self.assertIn("error", replies[9004])  # bilinmeyen araç isteği: hata (izin yok)

    def test_antigravity_sandbox_and_no_local_tools(self):
        launches = [json.loads(line[len("agy "):]) for line in self.calls if line.startswith("agy [")]
        self.assertTrue(launches)
        for args in launches:
            self.assertIn("--sandbox", args)
            self.assertIn("--include-default-customizations=false", args)
        replies = self.lines("agy> izin-yaniti")
        self.assertTrue(replies)
        for reply in replies:
            self.assertEqual(json.loads(reply)["result"], {"outcome": {"outcome": "cancelled"}})

    def test_temporary_folders_private(self):
        cache = self.cache / "cache"
        self.assertTrue(cache.is_dir())
        self.assertEqual(stat.S_IMODE(cache.stat().st_mode), 0o700)
        if not CORE:
            for provider in H.PROVIDERS.values():
                self.assertEqual(stat.S_IMODE(provider.workdir.stat().st_mode), 0o700)
            self.assertEqual(stat.S_IMODE(H.Conversation().directory.stat().st_mode), 0o700)
        # Arka ucun kendi açtığı geçici klasörler (sağlayıcı ve konuşma klasörleri) de 0700.
        folders = [p for p in self.tmp.iterdir() if p.name.startswith("aia-sor-")]
        names = {p.name.rsplit("-", 1)[0] for p in folders}
        self.assertTrue({"aia-sor-chatgpt", "aia-sor-claude", "aia-sor-gemini", "aia-sor-konusma"} <= names, names)
        for folder in folders:
            self.assertEqual(stat.S_IMODE(folder.stat().st_mode), 0o700, folder)


class AppleScript(unittest.TestCase):
    """osascript'e giden betiklerde yalnızca sabitler ve izin listesindeki paket kimlikleri yer alır."""

    def test_no_outside_text_in_scripts(self):
        source = PANEL.read_text(encoding="utf-8")
        blocks = re.findall(r'run\("""(.*?)"""\)', source, re.S)
        self.assertGreaterEqual(len(blocks), 5)
        used = set()
        for block in blocks:
            used.update(re.findall(r"\\\((.*?)\)", block))
        self.assertLessEqual(used, {"bundleID", "script", "jsOff"}, used)
        # bundleID yalnızca sabit kümelerle eşleştikten sonra betiğe girer; script ve jsOff sabit.
        self.assertRegex(source, r'let script = "JSON\.stringify\(')
        self.assertRegex(source, r'private static let jsOff = "[^"\\]*"')
        self.assertNotIn("NSAppleScript(source:", source)
        self.assertEqual(len(re.findall(r'run\("', source)), len(blocks))  # tek satırlık, değişkenli betik yok


if __name__ == "__main__":
    unittest.main(verbosity=2)
