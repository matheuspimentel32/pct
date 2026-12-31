#!/usr/bin/env python3
"""Ataque ao PCT de teste, na ordem do OWASP Top 10 web. Só contra uma cópia local, porque deixa registros falsos nela.

  export PCT_LOCAL_ATAQUE=1 PCT_LOCAL_DADOS=/tmp/pct-copia PCT_LOCAL_PORTA=8095 PCT_LOCAL_PORTA_SIM=8096 PCT_LOCAL_PORTA_PG=55496
  scripts/local.sh                   sobe a cópia, com pessoas fictícias só nela
  scripts/ataque-web.py              testa a cópia; termina em cerca de um minuto
  scripts/ataque-web.py --banco-fora também desliga e religa o PostgreSQL da cópia
  scripts/local.sh apagar            apaga a cópia

Com PCT_LOCAL_SEM_SSO=1 na criação, a cópia não tem login corporativo e o ataque usa os usuários locais. Rode nos dois modos.
Ele faz o primeiro acesso da root da cópia: rode numa cópia recém-criada.

Só biblioteca padrão. Sai com 1 se algum ataque passar.
"""
import base64, concurrent.futures as cf, glob, hashlib, hmac, html, http.client, io, os, re, socket, subprocess, sys, struct, time, urllib.parse as up, zipfile

RAIZ = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DADOS, PORTA, PORTA_SIM = os.environ.get("PCT_LOCAL_DADOS", ""), int(os.environ.get("PCT_LOCAL_PORTA", "0")), int(os.environ.get("PCT_LOCAL_PORTA_SIM", "0"))
ORIGEM = f"http://localhost:{PORTA}"
VAZOU = re.compile(r"SQLSTATE|\bpgx\b|\bpanic\b|goroutine|\.go:\d+|/home/|syntax error|ERROR:|stack trace", re.I)
falhas, feitos = [], 0
SENHA = "Uma frase de ataque 13!"  # só existe na cópia


def conferir(risco, nome, ok, detalhe=""):
    global feitos
    feitos += 1
    if not ok:
        falhas.append(f"{risco} {nome}: {str(detalhe)[:300]}")


class R:
    def __init__(s, r, corpo):
        s.st, s.cab, s.corpo, s.cookies = r.status, r.headers, corpo.decode("utf-8", "replace"), r.headers.get_all("Set-Cookie") or []


def pedir(metodo, caminho, cookie="", corpo=None, cab=None, porta=PORTA, bruto=False):
    c = http.client.HTTPConnection("127.0.0.1", porta, timeout=30)
    h = {"Host": f"localhost:{porta}"} | ({"Cookie": cookie} if cookie else {})
    if metodo == "POST" and not bruto:
        h |= {"Origin": ORIGEM}
    if isinstance(corpo, dict):
        corpo = up.urlencode(corpo, doseq=True); h["Content-Type"] = "application/x-www-form-urlencoded"
    try:
        c.request(metodo, caminho, corpo, h | (cab or {}))
        r = c.getresponse()
        return R(r, r.read())
    finally:
        c.close()


def enviar(caminho, cookie, campos, arquivo=None, cab=None, campo="arquivo"):
    """Formulário com arquivo, como o navegador manda. O arquivo é (nome, conteúdo)."""
    lim, b = "XyZ", b""
    for k, v in campos.items():
        b += f'--{lim}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode()
    if arquivo:
        b += f'--{lim}\r\nContent-Disposition: form-data; name="{campo}"; filename="{arquivo[0]}"\r\nContent-Type: application/pdf\r\n\r\n'.encode() + arquivo[1] + b"\r\n"
    return pedir("POST", caminho, cookie, b + f"--{lim}--\r\n".encode(), {"Content-Type": f"multipart/form-data; boundary={lim}"} | (cab or {}))


def biscoito(r, nome="pct"):
    for x in r.cookies:
        if x.startswith(nome + "="):
            return x.split(";")[0]
    return ""


def sem_sso():
    return open(DADOS + "/semeado").read().strip() == "sem-sso"


def com_senha(usuario, senha):
    return biscoito(pedir("POST", "/entrar", "", {"login": usuario, "senha": senha}))


chaves, reservas = {}, {}  # segundo fator de cada usuário local: chave do aplicativo e códigos de recuperação


def totp(chave, passos=0):
    m = hmac.new(base64.b32decode(chave), struct.pack(">q", int(time.time()) // 30 + passos), hashlib.sha1).digest()
    return f"{(struct.unpack_from('>I', m, m[-1] & 15)[0] & 0x7FFFFFFF) % 1000000:06d}"


def cadastrar_fator(usuario, c):
    r = pedir("GET", "/segundo-fator", c)
    m = re.search(r'id="chave" readonly value="([A-Z2-7]+)"', r.corpo)
    if not m:
        return ""
    r = pedir("POST", "/segundo-fator", c, {"csrf": csrf(c, "/segundo-fator"), "acao": "confirmar", "codigo": totp(m[1])})
    chaves[usuario], reservas[usuario] = m[1], re.findall(r"<code>([A-Z2-7-]{14})</code>", r.corpo)
    return biscoito(r)


def provar(usuario, c, codigo):
    return biscoito(pedir("POST", "/entrar/codigo", c, {"csrf": csrf(c, "/entrar/codigo"), "codigo": codigo}))


def primeiro_acesso(usuario, senha):
    c = com_senha(usuario, senha)
    if c and usuario in chaves:
        c = provar(usuario, c, reservas[usuario].pop())  # o código do aplicativo só vale uma vez a cada 30 segundos
    if c:
        pedir("POST", "/senha", c, {"csrf": csrf(c, "/senha"), "atual": senha, "nova": SENHA, "repetir": SENHA})
    if c and usuario != "root" and usuario not in chaves:
        c = cadastrar_fator(usuario, c)
    return c


_root = []


def root():
    if not _root:
        _root.append(com_senha("root", SENHA) or primeiro_acesso("root", "root"))
    return _root[0]


def provisoria(r):
    m = re.search(r'id="provisoria" readonly value="([^"]+)"', r.corpo)
    return m[1] if m else ""


def email(n):
    return re.search(r"[\w.]+@exemplo\.test", pedir("GET", f"/pessoas/{n}", root()).corpo)[0]


def entrar(n):
    if sem_sso():
        s = provisoria(pedir("POST", f"/pessoas/{n}/senha", root(), {"csrf": csrf(root(), "/senha")}))
        return primeiro_acesso(email(n), s)
    a = pedir("GET", "/sso/entrar?volta=/")
    ida = up.urlsplit(a.cab["Location"])
    b = pedir("GET", ida.path + "?" + ida.query + f"&pessoa=10000000-0000-4000-8000-{n:012d}", porta=ida.port)
    volta = up.urlsplit(b.cab["Location"])
    return biscoito(pedir("GET", volta.path + "?" + volta.query, biscoito(a, "pct-sso")))


def csrf(cookie, tela="/reportes/novo"):
    m = re.search(r'name="csrf" value="([^"]+)"', pedir("GET", tela, cookie).corpo)
    return m[1] if m else ""


def rotas():
    s = open(RAIZ + "/internal/web/rotas_lista.go").read()
    for m, c, p in re.findall(r'Metodo: "(\w+)", Caminho: "([^"]+)", Perm: ([^,]+),', s):
        yield m, re.sub(r"\{\w+\}", "1", c.replace("{$}", "")), p.strip('"')


PERFIS = {
    "anonimo": set(), "elisa": {"participar"}, "carla": {"participar", "relatorios.ver", "ranking.completo"},
    "fabio": {"participar", "relatorios.ver", "conteudo.gerir"},
}


def a01(ck):
    """Cada rota, com cada perfil sem a permissão, por GET e POST com token válido."""
    def uma(x):
        quem, (m, cam, perm) = x
        if perm in ("publica", "logada") or perm in PERFIS[quem]:
            return
        r = pedir(m, cam, ck.get(quem, ""), {"csrf": tk.get(quem, "x")} if m == "POST" else None)
        quer = (303, 401) if quem == "anonimo" else (404, 400, 403)
        conferir("A01", f"{quem} {m} {cam}", r.st in quer and (r.st != 303 or r.cab["Location"].startswith("/entrar")), r.st)
    tk = {q: csrf(c) for q, c in ck.items()}
    with cf.ThreadPoolExecutor(8) as e:
        list(e.map(uma, [(q, r) for q in PERFIS for r in rotas()]))
    # registros de outra pessoa
    diego = entrar(4)
    for u in ("/reportes/1", "/reportes/2", "/reportes/3", "/reportes/1/anexo", "/gestao/pessoas/5/pontos", "/treinos/20", "/treinos/29", "/treinos/20/pdf"):
        conferir("A01", f"registro alheio {u}", (r := pedir("GET", u, diego)).st == 404, r.st)
    # retorno para outro site
    for v in ("//mal.test", "https://mal.test", "/\\mal.test", "/\t/mal.test", "/\r\n//mal.test", "\\\\mal.test", "/%0d%0aLocation:%20https://mal.test", "javascript:alert(1)", "/..//mal.test"):
        r = pedir("POST", "/idioma", "", {"idioma": "pt-BR", "volta": v})
        loc = r.cab.get("Location", "/")
        conferir("A01", f"retorno {v!r}", up.urlsplit(up.urljoin(ORIGEM + "/idioma", loc.replace("\\", "/"))).netloc == f"localhost:{PORTA}" and not re.search(r"[\t\r\n\\]", loc), loc)
    for u in ("/estatico/", "/estatico/../go.mod", "/estatico/..%2f..%2fgo.mod", "/estatico/%2e%2e/%2e%2e/etc/passwd", "/.git/config", "/.env", "/debug/pprof/", "/marca/logo/../../etc/passwd"):
        r = pedir("GET", u)
        conferir("A01", f"arquivo {u}", r.st in (301, 303, 307, 400, 404) and "module pct" not in r.corpo and "root:" not in r.corpo, r.st)


def a02():
    r = pedir("GET", "/entrar")
    for k, v in {"X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff", "Cache-Control": "no-store", "Referrer-Policy": "same-origin"}.items():
        conferir("A02", k, r.cab.get(k) == v, r.cab.get(k))
    csp = r.cab.get("Content-Security-Policy", "")
    conferir("A02", "CSP estrita", "default-src 'none'" in csp and "unsafe" not in csp and "*" not in csp, csp)
    conferir("A02", "sem script nem estilo na página", not re.search(r"<script(?![^>]*src=)|<style|\son\w+=|\sstyle=", r.corpo), "código na página")
    conferir("A02", "versão exposta", not any(k in r.cab for k in ("Server", "X-Powered-By")), dict(r.cab))
    for m in ("TRACE", "PUT", "DELETE", "CONNECT", "FOO"):
        conferir("A02", f"método {m}", (r := pedir(m, "/entrar")).st in (400, 403, 404, 405, 501), r.st)
    r = pedir("GET", "/entrar", cab={"X-Forwarded-Host": "mal.test", "X-Forwarded-Proto": "https"})
    conferir("A02", "host injetado", "mal.test" not in r.corpo + str(r.cab), "refletiu")
    r = pedir("GET", "/entrar", cab={"Origin": "https://mal.test"})
    conferir("A02", "CORS fechado", "Access-Control-Allow-Origin" not in r.cab, dict(r.cab))
    # o Postgres e o simulador só atendem neste computador, e o banco recusa conexão sem TLS
    ips = [i for i in subprocess.run(["hostname", "-I"], capture_output=True, text=True).stdout.split() if ":" not in i]
    pg = int(open(DADOS + "/pg/porta").read())
    for ip in ips:
        for p in (PORTA, PORTA_SIM, pg):
            with socket.socket() as s:
                s.settimeout(1)
                conferir("A02", f"porta {p} fechada para a rede", s.connect_ex((ip, p)) != 0, ip)


def a04(ck):
    if sem_sso():
        conferir("A04", "login corporativo desligado", (r := pedir("GET", "/sso/entrar?volta=/")).st == 409, r.st)
        return
    s = pedir("GET", "/sso/entrar?volta=/")
    for x in s.cookies:
        conferir("A04", "cookie do login", "HttpOnly" in x and "SameSite=Lax" in x, x)
    conferir("A04", "login não leva segredo na URL", "secret" not in s.cab["Location"], "segredo")


INJECOES = ["'", "' OR '1'='1", "1;DROP TABLE pessoas--", "%' UNION SELECT senha FROM contas--", "\\", "{{1337*1337}}", "${1337*1337}", "<script>alert(7331)</script>", '"><img src=x onerror=alert(7331)>', "\u202e\u0000x", "%00", "9" * 40, "-1", "1e309", "\r\nX-Injetado: 1", "A" * 5000]


def a05(ck):
    ana = ck["ana"]
    alvos = [("/pessoas", "busca"), ("/pessoas", "area"), ("/pessoas", "situacao"), ("/treinos", "busca"), ("/treinos", "tema"), ("/treinos", "nivel"), ("/treinos", "situacao"), ("/gestao/treinos", "busca"), ("/gestao/treinos", "tema"),
             ("/relatorios", "busca"), ("/relatorios/1", "area"), ("/relatorios/1", "situacao"), ("/relatorios/1", "ano"), ("/ranking", "ciclo"), ("/ranking", "mes"), ("/pontos", "ciclo"), ("/gestao/acoes/nova", "uso"), ("/gestao/acoes/lancar", "pessoa"), ("/gestao/phishing/modelo", "formato"), ("/auditoria", "acao"), ("/auditoria", "antes"), ("/reportes", "estado"), ("/reportes", "area"), ("/reportes", "de"), ("/contestacoes", "estado"), ("/contestacoes", "area"), ("/contestacoes", "ate"), ("/", "de"), ("/", "ate"), ("/", "area"), ("/painel/obrigatorios", "area"), ("/painel/obrigatorios", "de"), ("/painel/obrigatorios", "situacao"), ("/painel/obrigatorios", "pagina"), ("/gestao/phishing/1", "area"), ("/entrar", "volta"), ("/sso/retorno", "state")]

    def uma(x):
        (cam, q), v = x
        r = pedir("GET", cam + "?" + up.urlencode({q: v}), ana)
        conferir("A05", f"{cam}?{q}={v[:30]!r}", r.st < 500 and not VAZOU.search(r.corpo) and "<script>alert(7331)" not in r.corpo and "onerror=alert(7331)>" not in r.corpo and "X-Injetado" not in r.cab and "1787569" not in r.corpo, r.st)
    with cf.ThreadPoolExecutor(8) as e:
        list(e.map(uma, [(a, v) for a in alvos for v in INJECOES]))
    for i in ("abc", "0", "-1", "99999999999999999999", "1%27", "1/../2", "%00"):
        for base in ("/pessoas/", "/treinos/", "/reportes/", "/gestao/treinos/", "/relatorios/", "/gestao/acoes/", "/gestao/ciclos/", "/gestao/phishing/", "/gestao/temas/"):
            r = pedir("GET", base + i, ana)
            conferir("A05", f"id {base}{i}", r.st in (301, 307, 400, 404) and not VAZOU.search(r.corpo), r.st)
        for u in (f"/gestao/ciclos/{i}/fechar", f"/gestao/ciclos/{i}/fechamentos", f"/gestao/ciclos/1/fechamentos/{i}/csv"):
            r = pedir("GET", u, ana)
            conferir("A05", f"id {u}", r.st in (301, 307, 400, 404) and not VAZOU.search(r.corpo), r.st)
    # texto guardado: aparece escapado para quem decide
    elisa = ck["elisa"]
    veneno = "<script>alert(7331)</script>\"'><svg onload=alert(7331)>"
    r = enviar("/reportes/novo", elisa, {"csrf": csrf(elisa), "categoria": "1", "ocorrido": time.strftime("%Y-%m-%d"), "descricao": veneno, "outro": ""})
    ids = [int(i) for i in re.findall(r'href="/reportes/(\d+)"', pedir("GET", "/reportes", ana).corpo)]
    tela = pedir("GET", f"/reportes/{max(ids)}", ana).corpo
    conferir("A05", "texto guardado escapado", "7331" in tela and "<script>alert" not in tela and "<svg onload" not in tela, r.st)


def a06(ck):
    """Desenho: corrida, repetição e envio enorme."""
    t0 = time.time()
    try:
        r = pedir("POST", "/entrar", "", b"a=" + b"x" * (12 << 20), {"Content-Type": "application/x-www-form-urlencoded"})
        conferir("A06", "corpo enorme", r.st in (400, 403, 413), r.st)
    except OSError:
        conferir("A06", "corpo enorme", True)  # o servidor cortou a conexão
    conferir("A06", "corpo enorme não prende", time.time() - t0 < 10, time.time() - t0)
    r = pedir("GET", "/entrar", cab={"X-Enche": "a" * 60000})
    conferir("A06", "cabeçalho enorme", r.st == 431, r.st)
    r = pedir("GET", "/treinos/1/video", ck["elisa"], cab={"Range": "bytes=" + ",".join("0-" for _ in range(2000))})
    conferir("A06", "muitos trechos no vídeo", r.st in (200, 206, 416) and len(r.corpo) < 200000, f"{r.st} {len(r.corpo)}")
    # pular o vídeo pela API: só o tempo decorrido conta, então é preciso alguém que ainda não começou
    for n in (19, 18, 17, 16, 13, 12, 7, 4):
        quem = entrar(n)
        tela = pedir("GET", "/treinos/1", quem).corpo
        if 'data-visto="0"' not in tela:
            continue
        t = csrf(quem)
        l = [pedir("POST", "/treinos/1/progresso", quem, {"csrf": t, "pos": p}).corpo for p in ("24", "24", "1e308", "NaN", "24")]
        conferir("A06", "vídeo pulado pela API", all('"ok":false' in x or "visto" not in x for x in l), l)
        m = re.search(r'name="texto" value="([^"]*)"', pedir("GET", "/treinos/2", quem).corpo)
        pedir("POST", "/treinos/1/declarar", quem, {"csrf": t, "aceite": "sim", "texto": html.unescape(m[1]) if m else "x"})
        conferir("A06", "declaração sem assistir", "data-pronto" in pedir("GET", "/treinos/1", quem).corpo, "passou")
        break
    else:
        conferir("A06", "vídeo pulado pela API", False, "não testado: ninguém sem vídeo iniciado; recrie com scripts/local.sh apagar")


def a07(ck):
    # sessão antiga não serve depois de sair; token inventado não entra; sessão de antes do login não é reaproveitada
    tmp = entrar(12)
    conferir("A07", "sessão válida", pedir("GET", "/treinos", tmp).st == 200)
    pedir("POST", "/sair", tmp, {"csrf": csrf(tmp)})
    conferir("A07", "sessão depois de sair", pedir("GET", "/treinos", tmp).st == 303)
    for c in ("pct=x", "pct=" + "A" * 43, "pct=", "pct=" + tmp[4:-1] + ("A" if tmp[-1] != "A" else "B")):
        conferir("A07", "token inventado", pedir("GET", "/treinos", c).st == 303, c[:12])
    fixo = "pct=" + "B" * 43
    a = pedir("GET", "/sso/entrar", fixo)
    conferir("A07", "sessão fixada", biscoito(a) != fixo, "aceitou")
    for u in ("/sso/retorno", "/sso/retorno?code=x&state=y", "/sso/retorno?error=access_denied"):
        conferir("A07", f"retorno forjado {u}", (r := pedir("GET", u)).st in (400, 401, 409) and not biscoito(r), r.st)
    # força bruta na root: depois de dez erros, nem a senha certa entra por um tempo
    f = lambda i: pedir("POST", "/entrar", "", {"login": "root", "senha": f"tentativa numero {i}"}, {"X-Forwarded-For": f"10.0.0.{i}"}).st
    with cf.ThreadPoolExecutor(4) as e:
        st = list(e.map(f, range(14)))
    conferir("A07", "limite de tentativas, sem confiar em X-Forwarded-For", 429 in st, st)
    def tempo(login):
        t0 = time.time()
        return pedir("POST", "/entrar", "", {"login": login, "senha": "x"}), time.time() - t0
    (a, ta), (b, tb) = tempo("bruno.teste@exemplo.test"), tempo("naoexiste@exemplo.test")
    limpa = lambda r: re.sub(r'name="csrf" value="[^"]*"', "", r.corpo)
    conferir("A07", "não revela se a conta existe", a.st == b.st and limpa(a) == limpa(b), (a.st, b.st))
    conferir("A07", "nem pelo tempo de resposta", min(ta, tb) > max(ta, tb) / 4, (ta, tb))
    usuarios_locais(ck)
    # muitos usuários da mesma origem: a partir de certo ponto, ninguém tenta mais
    with cf.ThreadPoolExecutor(4) as e:
        st = list(e.map(lambda i: pedir("POST", "/entrar", "", {"login": f"alvo{i}@exemplo.test", "senha": "x"}).st, range(60)))
    conferir("A07", "limite por origem", 429 in st, st)


def usuarios_locais(ck):
    """Cadastro, perfis e senhas no PCT: só sem login corporativo, só pela administração e nunca sobre si mesmo."""
    r0, t = root(), csrf(root(), "/senha")
    novo = {"csrf": t, "nome": "Novo Ataque", "email": f"ataque{int(time.time())}@exemplo.test", "perfil": "colaboradores"}
    if not sem_sso():
        for u in (r0, ck["ana"]):
            conferir("A07", "segundo fator do PCT não existe para a root nem para o login corporativo", (r := pedir("GET", "/segundo-fator", u)).st == 404, r.st)
        for cam, c in (("/pessoas", novo), ("/pessoas/5/senha", {"csrf": t}), ("/pessoas/5/segundo-fator", {"csrf": t}), ("/pessoas/5/perfis", {"csrf": t, "perfil": "administrador"})):
            r = pedir("POST", cam, r0, c)
            conferir("A07", f"com login corporativo, recusa {cam}", r.st == 303 and not provisoria(r), r.st)
        conferir("A07", "nada foi cadastrado", "Novo Ataque" not in pedir("GET", "/pessoas?busca=ataque", r0).corpo, "cadastrou")
        return
    for nome, muda in {"perfil da root": {"perfil": "emergencia"}, "perfil da root junto": {"perfil": ["colaboradores", "emergencia"]}, "sem perfil": {"perfil": ""}, "e-mail igual ao de outro": {"email": "ANA.exemplo@exemplo.test"}, "e-mail root": {"email": "root"},
                       "quebra no e-mail": {"email": "a@b.test\r\nBcc: c@d.test"}, "vários e-mails": {"email": "a@b.test,c@d.test"}, "departamento inexistente": {"area": "999999"}}.items():
        conferir("A07", f"cadastro com {nome}", (r := pedir("POST", "/pessoas", r0, novo | muda)).st == 303 and not provisoria(r), r.st)
    r = pedir("POST", "/pessoas", r0, novo | {"nome": "<script>alert(7331)</script>"})
    s = provisoria(r)
    conferir("A05", "nome com script na tela da senha", s and "<script>alert" not in r.corpo, r.st)
    conferir("A02", "senha provisória fora do cache", r.cab.get("Cache-Control") == "no-store", r.cab.get("Cache-Control"))
    c = com_senha(novo["email"], s)
    for u in ("/", "/treinos", "/reportes", "/pontos"):
        conferir("A07", f"provisória não abre {u}", (x := pedir("GET", u, c)).st == 303 and x.cab["Location"] == "/senha", x.st)
    segundo_fator(novo["email"], s)
    ana, ta = ck["ana"], csrf(ck["ana"], "/pessoas/2")
    for cam, campos in (("/pessoas/1/senha", {}), ("/pessoas/1/segundo-fator", {}), ("/pessoas/1/perfis", {"perfil": "colaboradores"})):
        x = pedir("POST", cam, ana, {"csrf": ta} | campos)
        conferir("A01", f"sobre si mesmo: {cam}", x.st == 303 and not provisoria(x), x.st)
    x = pedir("POST", "/gestao/sso/ativar", r0, {"csrf": t, "versao": "1"})
    conferir("A06", "ativar sem testar nem confirmar", com_senha(novo["email"], SENHA) != "", x.st)


def segundo_fator(usuario, provisoria):
    """Quem só tem a senha não passa da tela do código, e cada código vale uma vez."""
    conferir("A07", "root sem segundo fator", (r := pedir("GET", "/segundo-fator", root())).st == 404, r.st)

    def fechada(nome, c, unica):
        def uma(x):
            m, cam, perm = x
            if perm == "publica" or cam in (unica, "/sair"):
                return
            r = pedir(m, cam, c, {"csrf": tk} if m == "POST" else None)
            conferir("A07", f"{nome} {m} {cam}", r.st == 303 and r.cab["Location"] == unica, (r.st, r.cab.get("Location")))
        tk = csrf(c, unica)
        with cf.ThreadPoolExecutor(8) as e:
            list(e.map(uma, rotas()))
    c = com_senha(usuario, provisoria)
    pedir("POST", "/senha", c, {"csrf": csrf(c, "/senha"), "atual": provisoria, "nova": SENHA, "repetir": SENHA})
    fechada("sem cadastro", c, "/segundo-fator")
    antes = re.search(r'id="chave" readonly value="([A-Z2-7]+)"', pedir("GET", "/segundo-fator", c).corpo)[1]
    c2 = com_senha(usuario, SENHA)
    conferir("A07", "quem viu o QR code antes perde a sessão", (r := pedir("GET", "/segundo-fator", c)).st == 303 and "/entrar" in r.cab["Location"], r.st)
    for acao in ("codigos", "trocar", "cancelar"):
        r = pedir("POST", "/segundo-fator", c2, {"csrf": csrf(c2, "/segundo-fator"), "acao": acao, "senha": SENHA, "codigo": "000000"})
        conferir("A07", f"{acao} sem cadastro", r.st == 303 and not biscoito(r), r.st)
    dentro = cadastrar_fator(usuario, c2)
    conferir("A07", "chave do cadastro abandonado não é reaproveitada", dentro and chaves[usuario] != antes, "igual")
    conferir("A07", "sessão só com a senha não vira completa", dentro != c2 and pedir("GET", "/treinos", c2).st == 303 and pedir("GET", "/treinos", dentro).st == 200)
    c = com_senha(usuario, SENHA)
    fechada("sem código", c, "/entrar/codigo")
    conferir("A07", "sessão sem código não mostra a conta", usuario not in (x := pedir("GET", "/entrar/codigo", c).corpo) and "<nav" not in x, "mostrou")
    conferir("A07", "código sem CSRF", (r := pedir("POST", "/entrar/codigo", c, {"codigo": reservas[usuario][0]})).st == 403, r.st)
    # o mesmo código em vários logins ao mesmo tempo: só um entra
    for nome, cod in (("de recuperação", reservas[usuario].pop()), ("do aplicativo", totp(chaves[usuario], 1))):
        l = [com_senha(usuario, SENHA) for _ in range(4)]
        with cf.ThreadPoolExecutor(4) as e:
            n = sum(1 for x in e.map(lambda s: provar(usuario, s, cod), l) if x)
        conferir("A07", f"código {nome} repetido ao mesmo tempo", n == 1, n)
    # palpites: depois de dez, nem o código certo serve, em nenhuma sessão
    for x in ("", "0", "' OR 1=1--", "٠٠٠٠٠٠", "0" * 5000, "000000", "111111"):
        conferir("A07", f"palpite {x[:10]!r}", not provar(usuario, c, x), "entrou")
    c = com_senha(usuario, SENHA)
    conferir("A07", "bloqueio por palpites", not provar(usuario, c, reservas[usuario][-1]), "entrou")
    conferir("A07", "quem já estava dentro continua", pedir("GET", "/treinos", dentro).st == 200)


def a08(ck):
    elisa, ana = ck["elisa"], ck["ana"]
    t = csrf(elisa)
    corpo = {"csrf": t, "categoria": "1", "ocorrido": "2026-01-01", "descricao": "x"}
    for nome, c, h in (("sem token", corpo | {"csrf": ""}, {}), ("token de outra pessoa", corpo | {"csrf": csrf(ana)}, {}), ("outra origem", corpo, {"Origin": "https://mal.test"}), ("outro site", corpo, {"Origin": "https://mal.test", "Sec-Fetch-Site": "cross-site"}), ("sem origem, de outro site", corpo, {"Origin": "null", "Sec-Fetch-Site": "cross-site"})):
        conferir("A08", f"envio {nome}", (r := enviar("/reportes/novo", elisa, c, None, h)).st == 403, r.st)
    ta = csrf(ana, "/pessoas/2")
    material = lambda: re.findall(r"[\w.-]+\.(?:pdf|mp4)", pedir("GET", "/gestao/treinos/2/video", ana).corpo)
    antes = material()
    for nome, b in (("page.svg", b"<svg xmlns='http://www.w3.org/2000/svg' onload='alert(1)'/>"), ("x.pdf", b"<html><script>alert(1)</script>"), ("x.mp4", b"\0\0\0\x18ftypisom" + b"\0" * 64), ("x.pdf", b"MZ" + b"\0" * 600), ("../../../x.pdf", b"PK\3\4" + b"\0" * 100)):
        r = enviar("/gestao/treinos/2/video", ana, {"csrf": ta}, (nome, b))
        conferir("A08", f"arquivo falso {nome}", r.st < 500 and antes and material() == antes, r.st)


    # EICAR, o arquivo padrão de teste de antivírus, montado aqui para não ficar escrito no repositório
    eicar = ("X5O!P%@AP[4\\PZX54(P^)7CC)7}$" + "EICAR-STANDARD-" + "ANTIVIRUS-TEST-FILE!$H+H*").encode()
    zipado = io.BytesIO()
    with zipfile.ZipFile(zipado, "w") as z:
        z.writestr("xl/media/a.txt", eicar)
    # o tipo é conferido antes do antivírus: para chegar a ele, o PDF leva o EICAR como arquivo embutido
    embutido = b"%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\n2 0 obj<</Type/EmbeddedFile/Length 68>>stream\n" + eicar + b"\nendstream endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n"
    guardados = lambda: sorted(os.listdir(DADOS + "/arquivos"))
    disco = guardados()
    for nome, u, quem, tk, c, b in (("anexo.txt", "/reportes/novo", elisa, t, corpo, eicar), ("planilha.xlsx", "/gestao/phishing/1/importar", ana, ta, {}, zipado.getvalue()), ("material.pdf", "/gestao/treinos/2/video", ana, ta, {}, embutido)):
        r = enviar(u, quem, c | {"csrf": tk}, (nome, b), campo="anexo" if nome == "anexo.txt" else "arquivo")
        tela = pedir("GET", r.cab.get("Location", "/"), quem).corpo
        conferir("A08", f"EICAR em {nome}", r.st == 303 and "Arquivo bloqueado: possível ameaça detectada." in tela and guardados() == disco and material() == antes, (r.st, r.cab.get("Location")))
    # ciclo: sem confirmação, fora de hora ou sem justificativa, nada fecha nem reabre
    for u, c in (("/gestao/ciclos/1/fechar", {"observacao": "x", "confirmacao": "sim"}), ("/gestao/ciclos/1/fechar", {"observacao": " ", "confirmacao": "confirmar"}), ("/gestao/ciclos/2/fechar", {"observacao": "x", "confirmacao": "confirmar"}), ("/gestao/ciclos/3/fechar", {"observacao": "x", "confirmacao": "confirmar"}), ("/gestao/ciclos/1/reabrir", {"versao": "1", "justificativa": "x"})):
        r = pedir("POST", u, ana, c | {"csrf": ta})
        conferir("A08", f"ciclo {u} {c}", r.st in (303, 404) and 'class="selo fechado"' not in pedir("GET", "/gestao/ciclos", ana).corpo, r.st)
    # datas do ciclo: só reaberto. Participação: ninguém muda a própria, e quem está fora não recebe ponto
    for u, c, frase in (("/gestao/ciclos/1/datas", {"inicio": "2020-01-01", "fim": "2020-12-31", "justificativa": "x", "mudancas": "0"}, "com o ciclo reaberto"), ("/gestao/ciclos/2/datas", {"inicio": "2020-01-01", "fim": "2020-12-31", "justificativa": "x", "mudancas": "0"}, "com o ciclo reaberto"),
                        ("/gestao/participantes", {"nova": "dentro", "pessoa": "1"}, "ninguém decide sobre si mesmo"), ("/gestao/participantes", {"nova": "talvez", "pessoa": "4"}, "Selecione uma opção válida"), ("/gestao/participantes", {"nova": "fora", "pessoa": "4 OR 1=1"}, "Selecione uma opção válida"),
                        ("/gestao/participantes", {"nova": "area", "volta": "//exemplo.test/x"}, "Selecione ao menos um"), ("/gestao/pessoas/3/pontos", {"valor": "50", "data": "2026-12-01", "motivo": "x"}, "Esta pessoa não participa do Security Champions")):
        r = pedir("POST", u, ana, c | {"csrf": ta})
        para = r.cab.get("Location", "")
        conferir("A08", f"participação e datas: {u} {c}", r.st == 303 and para.startswith("/gestao/") and frase in pedir("GET", para, ana).corpo, (r.st, para))
    for u, c in (("/gestao/ciclos/1/datas", {"inicio": "2020-01-01", "fim": "2020-12-31", "justificativa": "x", "mudancas": "0"}), ("/gestao/participantes", {"nova": "dentro", "pessoa": "5"})):
        r = pedir("POST", u, elisa, c | {"csrf": t})
        conferir("A01", f"colaboradora em {u}", r.st == 404, r.st)
    # trilha: o usuário de banco da aplicação só insere e consulta
    env = dict(re.findall(r"^export (PCT_DB_URL)='([^']+)'", open(DADOS + "/local.env").read(), re.M))
    u = up.urlsplit(env["PCT_DB_URL"]); q = dict(up.parse_qsl(u.query))
    pg = os.environ | {"PGHOST": u.hostname, "PGPORT": str(u.port), "PGUSER": u.username, "PGPASSWORD": u.password, "PGDATABASE": u.path[1:], "PGSSLMODE": q["sslmode"], "PGSSLROOTCERT": q["sslrootcert"], "LC_ALL": "C"}
    for sql in ("UPDATE pct.auditoria SET acao='x'", "DELETE FROM pct.auditoria", "TRUNCATE pct.auditoria", "ALTER TABLE pct.auditoria DISABLE TRIGGER ALL", "DROP TABLE pct.auditoria", "SET session_replication_role=replica", "SET ROLE pct_migrator"):
        r = subprocess.run(["psql", "-X", "-w", "-v", "ON_ERROR_STOP=1", "-c", sql], env=pg, capture_output=True, text=True)
        conferir("A08", f"banco: {sql}", r.returncode != 0 and re.search("permission denied|must be owner|must be able to", r.stderr), r.stderr or "passou")
    ponto = "INSERT INTO pct.lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) VALUES (3, 500, '2026-12-01', '2026-12-01', 'ajuste', 'x', 1, now())"
    r = subprocess.run(["psql", "-X", "-w", "-v", "ON_ERROR_STOP=1", "-c", ponto], env=pg, capture_output=True, text=True)
    conferir("A08", "banco: ponto para quem não participa", r.returncode != 0 and "fora do Security Champions" in r.stderr, r.stderr or "passou")
    for sql in ("UPDATE pct.ciclo_datas SET justificativa='x'", "DELETE FROM pct.ciclo_datas", "TRUNCATE pct.ciclo_datas"):
        r = subprocess.run(["psql", "-X", "-w", "-v", "ON_ERROR_STOP=1", "-c", sql], env=pg, capture_output=True, text=True)
        conferir("A08", f"banco: {sql}", r.returncode != 0 and "permission denied" in r.stderr, r.stderr or "passou")
    r = subprocess.run(["psql", "-X", "-w", "-At", "-c", "SELECT count(*) > 0 FROM pct.auditoria"], env=pg, capture_output=True, text=True)
    conferir("A08", "banco: a consulta à trilha funciona", r.stdout.strip() == "t", r.stderr)
    r = pedir("POST", "/auditoria/verificar", ana, {"csrf": ta})
    conferir("A08", "trilha íntegra depois do ataque", 'class="selo ok"' in pedir("GET", "/auditoria", ana).corpo or "Nenhuma divergência" in pedir("GET", "/auditoria", ana).corpo, r.st)

    # planilhas feitas para derrubar, enganar ou consumir a memória
    def excel(aba, extra=()):
        b = io.BytesIO()
        with zipfile.ZipFile(b, "w", zipfile.ZIP_DEFLATED) as z:
            z.writestr("xl/worksheets/sheet1.xml", aba)
            for n, c in extra:
                z.writestr(n, c)
        return b.getvalue()
    cel = lambda *v: "<row>" + "".join(f'<c t="inlineStr"><is><t>{html.escape(x)}</t></is></c>' for x in v) + "</row>"
    folha = lambda c: f"<worksheet><sheetData>{c}</sheetData></worksheet>"
    cab = cel("E-mail", "Nome", "Clicou", "Submeteu dados", "Reportou")
    for nome, b in (("bomba", excel(folha(cab + "<row><c><v>" + "0" * (200 << 20) + "</v></c></row>"))), ("entidade externa", excel('<!DOCTYPE a [<!ENTITY e SYSTEM "file:///etc/passwd">]>' + folha(cab + "<row><c><v>&e;</v></c></row>"))),
                    ("zip quebrado", b"PK\3\4" + os.urandom(500)), ("xls antigo", b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1" + b"\0" * 500), ("sem colunas", excel(folha(cel("a", "b"))))):
        t0 = time.time()
        r = enviar("/gestao/phishing/1/importar", ana, {"csrf": ta}, (nome + ".xlsx", b))
        tela = pedir("GET", "/gestao/phishing/1", ana)
        conferir("A08", f"planilha: {nome}", r.st == 303 and "/importacoes/" not in r.cab["Location"] and "root:" not in tela.corpo and not VAZOU.search(tela.corpo) and time.time() - t0 < 10, (r.st, r.cab.get("Location"), time.time() - t0))
    r = enviar("/gestao/phishing/1/importar", ana, {"csrf": ta}, ("x.xlsx", excel(folha(cab + cel("ninguem@mal.test", "<script>alert(7331)</script>", "sim", "", "")))))
    tela = pedir("GET", r.cab.get("Location", "/"), ana).corpo
    conferir("A08", "planilha com script", "7331" in tela and "<script>alert" not in tela, r.st)


def a09(ck):
    tela = pedir("GET", "/auditoria?acao=acesso", ck["ana"]).corpo
    conferir("A09", "acesso negado fica na auditoria", "acesso.negado" in tela, "ausente")
    log = open(DADOS + "/pct.txt", encoding="utf-8", errors="replace").read()
    conferir("A09", "log sem e-mail, token ou senha", not re.search(r"@exemplo|csrf=|senha=|tentativa numero|pct=|code=", log), "vazou no log")
    conferir("A09", "log sem quebra forjada", all(l.startswith("{") or not l.strip() or "root" in l or "obrigatória" in l for l in log.splitlines()), "linha solta")
    segredos = [x for k in chaves for x in (chaves[k], *reservas[k])]
    conferir("A09", "log e auditoria sem o segundo fator", not any(x in log + tela for x in segredos), "vazou")
    conferir("A09", "log sem as senhas usadas aqui", SENHA not in log and "frase de ataque" not in tela, "vazou")
    conferir("A09", "nenhum pânico", "pânico" not in log and "panic" not in log, "pânico")


def a10(ck, fora):
    r = pedir("GET", "/nao-existe", ck["elisa"])
    conferir("A10", "página inexistente", r.st == 404 and not VAZOU.search(r.corpo), r.st)
    if not fora:
        return
    pg, env = sorted(glob.glob("/usr/lib/postgresql/*/bin/pg_ctl"))[-1], DADOS + "/pg"
    subprocess.run([pg, "-D", env + "/dados", "-m", "immediate", "-w", "stop"], check=True, capture_output=True)
    try:
        for u in ("/entrar", "/treinos", "/saude"):
            r = pedir("GET", u, ck["elisa"])
            conferir("A10", f"banco fora {u}", r.st in (500, 503) and not VAZOU.search(r.corpo), f"{r.st} {r.corpo[:150]}")
    finally:
        subprocess.run([pg, "-D", env + "/dados", "-l", env + "/servidor.txt", "-w", "start"], check=True, stdout=subprocess.DEVNULL)
    time.sleep(1)
    conferir("A10", "volta sozinho", (r := pedir("GET", "/treinos", ck["elisa"])).st == 200, r.st)


def main():
    if not (DADOS and PORTA and PORTA_SIM) or PORTA == 8090:
        sys.exit("rode numa cópia, não na instalação local: veja os comandos no começo deste arquivo")
    if pedir("GET", "/saude").st != 200:
        sys.exit("suba antes a cópia: scripts/local.sh")
    if not root():  # antes da força bruta, que bloqueia a conta por um tempo
        sys.exit("a root não entrou: rode numa cópia recém-criada")
    ck = {"ana": entrar(1), "elisa": entrar(5), "carla": entrar(3), "fabio": entrar(6)}
    if not all(ck.values()):
        sys.exit("não foi possível entrar: rode numa cópia recém-criada")
    a01({k: v for k, v in ck.items() if k != "ana"}); a02(); a04(ck); a05(ck); a06(ck); a07(ck); a08(ck); a09(ck); a10(ck, "--banco-fora" in sys.argv)
    print(f"{feitos} ataques, {len(falhas)} passaram")
    print("\n".join(falhas))
    return 1 if falhas else 0


if __name__ == "__main__":
    sys.exit(main())
