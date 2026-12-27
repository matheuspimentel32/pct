#!/usr/bin/env python3
"""Mede telas nos 7 tamanhos do baseline 7.1: rolagem horizontal e alvos de toque menores que 44 px.

Só biblioteca padrão e o Chrome já instalado (Linux ou Windows, visto do WSL). Faz só GET, só em localhost.

  medir-telas.py http://localhost:8080 / /projetos /admin
  MEDIR_COOKIE='sessao=...; idioma=en-US' medir-telas.py --idioma en-US http://localhost:8080 /projetos
  medir-telas.py --captura pasta http://localhost:8080 /projetos

O cookie de sessão vai pela variável MEDIR_COOKIE, e não por argumento, para não aparecer na lista de processos.
Sai com 1 se houver problema ou se alguma tela não puder ser medida.
"""
import argparse, html, http.client, http.server, json, os, re, shutil, subprocess, sys, tempfile, threading, time, urllib.parse

TAMANHOS = [(390, 844), (844, 390), (768, 1024), (1024, 768), (1366, 768), (1920, 1080), (2560, 1440)]
CHROME_WIN = "/mnt/c/Program Files/Google/Chrome/Application/chrome.exe"
JS = r"""
const R=[];
for(const f of document.querySelectorAll('iframe')){
  try{
    const d=f.contentDocument, e=d.documentElement;
    if(!d.body||!d.body.children.length) throw Error('tela vazia');
    d.querySelectorAll('details').forEach(x=>x.open=true);
    const L=f.clientWidth, sobra=e.scrollWidth-e.clientWidth, largos=[], pequenos=new Set();
    if(sobra>0) d.querySelectorAll('body *').forEach(x=>{if(x.getBoundingClientRect().right>L+1&&largos.length<4)largos.push(x.tagName+'.'+x.className)});
    d.querySelectorAll('button,select,textarea,summary,a[href],input:not([type=hidden])').forEach(x=>{
      let r=x.getBoundingClientRect(); if(!r.width||!r.height) return;
      const s=f.contentWindow.getComputedStyle(x); if(s.visibility==='hidden') return;
      // link no meio de uma frase é exceção aceita pela WCAG 2.5.8
      if(x.tagName==='A'&&s.display==='inline'&&x.closest('p')) return;
      let w=r.width,h=r.height; const l=x.closest('label'); if(l){const q=l.getBoundingClientRect();w=Math.max(w,q.width);h=Math.max(h,q.height)}
      if(w<43.5||h<43.5) pequenos.add(x.tagName+' "'+(x.textContent||x.name||'').trim().slice(0,30)+'" '+Math.round(w)+'x'+Math.round(h));
    });
    R.push({t:f.title,sobra,largos,pequenos:[...pequenos]});
  }catch(err){R.push({t:f.title,erro:String(err)})}
}
const p=document.createElement('pre');p.id='medida';p.textContent=JSON.stringify(R);document.body.replaceChildren(p);
"""


def proxy(base, cookie, idioma):
    """Repassa GET ao servidor e tira só os cabeçalhos que impediriam abrir a tela dentro de um quadro."""
    class P(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path.startswith("/__medir?"):
                q = urllib.parse.parse_qs(self.path.split("?", 1)[1])
                alvo = q["p"][0]
                if "l" in q:  # captura: o Chrome no Windows não abre janela com menos de 500 px, então o tamanho vem do quadro
                    corpo = f'<!doctype html><meta charset=utf-8><body style="margin:0"><iframe src="{html.escape(alvo)}" style="display:block;border:0;width:{int(q["l"][0])}px;height:{int(q["a"][0])}px"></iframe>'.encode()
                    self.responder(200, [("Content-Type", "text/html; charset=utf-8")], corpo)
                    return
                quadros = "".join(f'<iframe title="{l}x{a}" src="{html.escape(alvo)}" style="border:0;width:{l}px;height:{a}px"></iframe>' for l, a in TAMANHOS)
                corpo = f"<!doctype html><meta charset=utf-8><body>{quadros}<script>onload=()=>setTimeout(()=>{{{JS}}},1500)</script>".encode()
                self.responder(200, [("Content-Type", "text/html; charset=utf-8")], corpo)
                return
            c = http.client.HTTPConnection(base.hostname, base.port or 80, timeout=20)
            cab = {"Host": base.netloc, "Accept-Language": idioma}
            if cookie:
                cab["Cookie"] = cookie
            try:
                c.request("GET", self.path, headers=cab)
                r = c.getresponse()
                fora = {"x-frame-options", "content-security-policy", "content-length", "transfer-encoding", "connection", "set-cookie", "strict-transport-security"}
                self.responder(r.status, [(k, v) for k, v in r.getheaders() if k.lower() not in fora], r.read())
            except OSError:
                self.responder(502, [], b"")
            finally:
                c.close()

        def responder(self, status, cab, corpo):
            self.send_response(status)
            for k, v in cab:
                self.send_header(k, v)
            self.send_header("Content-Length", str(len(corpo)))
            self.end_headers()
            self.wfile.write(corpo)

        def log_message(self, *a):
            pass
    s = http.server.ThreadingHTTPServer(("127.0.0.1", 0), P)
    threading.Thread(target=s.serve_forever, daemon=True).start()
    return s


def situacao(base, caminho, cookie, idioma):
    c = http.client.HTTPConnection(base.hostname, base.port or 80, timeout=20)
    c.request("GET", caminho, headers={"Accept-Language": idioma, **({"Cookie": cookie} if cookie else {})})
    r = c.getresponse()
    return r.status, r.getheader("Location")


def main():
    a = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    a.add_argument("base"); a.add_argument("caminhos", nargs="+")
    a.add_argument("--idioma", default="pt-BR"); a.add_argument("--captura", metavar="PASTA")
    a.add_argument("--chrome", default=os.environ.get("CHROME"))
    o = a.parse_args()
    base = urllib.parse.urlsplit(o.base)
    if base.scheme != "http" or base.hostname not in ("localhost", "127.0.0.1"):
        a.error("use só um servidor local de teste: http://localhost:porta")
    chrome = o.chrome or next((c for n in ("google-chrome", "chromium", "chromium-browser") if (c := shutil.which(n))), None) or (CHROME_WIN if os.path.exists(CHROME_WIN) else None)
    if not chrome:
        a.error("Chrome não encontrado; indique com --chrome")
    win = chrome.endswith(".exe")
    cookie = os.environ.get("MEDIR_COOKIE", "")
    nativo = (lambda p: subprocess.check_output(["wslpath", "-w", p], text=True).strip()) if win else (lambda p: p)
    s = proxy(base, cookie, o.idioma)
    raiz = f"http://localhost:{s.server_port}"
    falhas = medidas = 0
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
        perfil = f"C:\\Windows\\Temp\\medir-telas-{os.getpid()}" if win else tmp + "/perfil"

        def abrir(*args):
            return subprocess.run([chrome, "--headless=new", "--disable-gpu", "--no-first-run", "--hide-scrollbars", f"--user-data-dir={perfil}", "--virtual-time-budget=8000", *args], capture_output=True, timeout=120).stdout.decode(errors="replace")

        for cam in o.caminhos:
            st, para = situacao(base, cam, cookie, o.idioma)
            if st != 200:  # sem isto, a tela de login seria medida no lugar da tela pedida
                print(f"NÃO MEDIDA {cam}: HTTP {st}" + (f", vai para {para}" if para else "")); falhas += 1; continue
            for _ in range(6):  # o Windows demora um instante para enxergar uma porta recém-aberta no WSL
                m = re.search(r'<pre id="medida">(.*?)</pre>', abrir("--dump-dom", f"{raiz}/__medir?" + urllib.parse.urlencode({"p": cam})), re.S)
                if m:
                    break
                time.sleep(1)
            if not m:
                print(f"NÃO MEDIDA {cam}: o Chrome não devolveu a medida"); falhas += 1; continue
            for r in json.loads(html.unescape(m[1])):
                if "erro" in r:
                    print(f"NÃO MEDIDA {cam} {r['t']}: {r['erro']}"); falhas += 1; continue
                medidas += 1
                if r["sobra"] > 0:
                    print(f"ROLAGEM {cam} {r['t']}: {r['sobra']} px a mais, em {', '.join(r['largos'])}"); falhas += 1
                if r["pequenos"]:
                    print(f"ALVO PEQUENO {cam} {r['t']}: {'; '.join(r['pequenos'][:8])}"); falhas += 1
            if o.captura:
                os.makedirs(o.captura, exist_ok=True)
                nome = re.sub(r"\W+", "-", cam).strip("-") or "inicio"
                for l, h in TAMANHOS:
                    destino = os.path.join(os.path.abspath(o.captura), f"{nome}-{o.idioma}-{l}x{h}.png")
                    abrir(f"--window-size={l},{h}", f"--screenshot={nativo(os.path.dirname(destino))}{'\\' if win else '/'}{os.path.basename(destino)}", f"{raiz}/__medir?" + urllib.parse.urlencode({"p": cam, "l": l, "a": h}))
                    if not os.path.exists(destino):
                        print(f"SEM CAPTURA {destino}"); falhas += 1
    s.shutdown()
    print(f"{medidas} medições, {falhas} problema(s), idioma {o.idioma}")
    return 1 if falhas else 0


if __name__ == "__main__":
    sys.exit(main())
