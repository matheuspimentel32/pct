// Listas de 15 em 15, filtros que se aplicam ao escolher e campos que só aparecem quando fazem sentido.
// Sem este arquivo as telas continuam funcionando: a lista sai inteira e os filtros mostram um botão.
(() => {
  const OPCOES = [15, 30, 50, 100];
  const ler = (g, k) => { try { return g().getItem(k); } catch { return null; } };
  const gravar = (g, k, v) => { try { g().setItem(k, v); } catch { /* navegação privada */ } };
  const local = () => localStorage, sessao = () => sessionStorage;

  function porVez() {
    const n = Number(ler(local, "itens"));
    return OPCOES.includes(n) ? n : 15;
  }

  function limitar(lista) {
    const itens = [...lista.children];
    if (lista.dataset.pronta || itens.length <= OPCOES[0]) return;
    lista.dataset.pronta = "sim";
    const barra = document.getElementById("mostrar-mais").content.firstElementChild.cloneNode(true);
    const conta = barra.querySelector("span"), mais = barra.querySelector("button"), quantos = barra.querySelector("select");
    const fim = document.querySelector("[data-fim]");
    let vistos = porVez();
    function mostrar() {
      let n = 0;
      // A linha da própria pessoa aparece sempre.
      itens.forEach((e, i) => { e.hidden = i >= vistos && !e.classList.contains("eu"); if (!e.hidden) n++; });
      conta.textContent = `${n} ${conta.dataset.de} ${itens.length}`;
      mais.hidden = n === itens.length;
      if (fim) fim.hidden = !mais.hidden;
    }
    quantos.value = vistos;
    mais.addEventListener("click", () => { vistos += porVez(); mostrar(); if (mais.hidden) quantos.focus(); });
    quantos.addEventListener("change", () => { gravar(local, "itens", quantos.value); vistos = Number(quantos.value); mostrar(); });
    (lista.closest(".tabela") ?? lista).after(barra);
    mostrar();
  }

  function depender(campo) {
    const dono = campo.closest("form").elements[campo.dataset.se];
    const ver = () => { campo.hidden = dono.value !== campo.dataset.valor; };
    dono.addEventListener("change", ver);
    ver();
  }

  const simples = s => s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();

  // Busca de treinamentos: mostra as opções enquanto a pessoa digita. Primeiro as que têm o texto no título.
  function sugerir(bloco) {
    if (bloco.dataset.pronta) return;
    bloco.dataset.pronta = "sim";
    const campo = bloco.querySelector("input"), lista = bloco.querySelector("ul");
    const itens = [...lista.children].map(e => ({ e, titulo: simples(e.querySelector("a").firstChild.textContent), tudo: simples(e.textContent) }));
    const fechar = () => { lista.hidden = true; };
    function mostrar() {
      const partes = simples(campo.value).trim().split(/\s+/).filter(Boolean);
      const cabe = t => partes.every(p => t.includes(p));
      const no = partes.length ? itens.filter(i => cabe(i.titulo)) : [];
      const outros = partes.length ? itens.filter(i => !no.includes(i) && cabe(i.tudo)) : [];
      const vistos = [...no, ...outros].slice(0, 8).map(i => i.e);
      lista.replaceChildren(...vistos);
      lista.hidden = !vistos.length;
    }
    campo.addEventListener("input", mostrar);
    campo.addEventListener("focus", () => { if (campo.value) mostrar(); });
    bloco.addEventListener("keydown", e => {
      const l = [...lista.querySelectorAll("a")], n = l.indexOf(document.activeElement);
      if (e.key === "Escape") { fechar(); campo.focus(); fechar(); }
      if (lista.hidden || (e.key !== "ArrowDown" && e.key !== "ArrowUp")) return;
      e.preventDefault();
      const para = n + (e.key === "ArrowDown" ? 1 : -1);
      (para < 0 ? campo : l[Math.min(para, l.length - 1)]).focus();
    });
    bloco.addEventListener("focusout", e => { if (!bloco.contains(e.relatedTarget)) fechar(); });
  }

  // Escolha de pessoas: busca, filtro de departamento e 15 por vez. Quem está marcado continua à vista quando não há busca.
  function escolher(bloco) {
    if (bloco.dataset.pronta) return;
    bloco.dataset.pronta = "sim";
    const itens = [...bloco.querySelectorAll("label.caixa")].map(e => ({ e, c: e.querySelector("input"), t: simples(e.textContent), a: e.dataset.area }));
    const filtro = bloco.querySelector(".filtro"), busca = filtro.querySelector("input"), area = filtro.querySelector("select");
    const conta = bloco.querySelector("[data-conta]"), todas = bloco.querySelector("[data-todas]"), nenhuma = bloco.querySelector("[data-nenhuma]");
    const barra = document.getElementById("mostrar-mais").content.firstElementChild.cloneNode(true);
    const total = barra.querySelector("span"), mais = barra.querySelector("button");
    barra.querySelector("label").remove();
    let limite = porVez();
    [...new Set(itens.map(i => i.a))].sort((x, y) => x.localeCompare(y)).forEach(a => area.add(new Option(a, a)));
    const filtrando = () => busca.value.trim() !== "" || area.value !== "";
    const cabe = i => (!area.value || i.a === area.value) && simples(busca.value).split(/\s+/).every(p => i.t.includes(p));
    function contar() {
      const n = itens.filter(i => i.c.checked).length;
      conta.textContent = n; nenhuma.hidden = !n; todas.hidden = !filtrando();
    }
    function mostrar() {
      let n = 0, vistos = 0, cabem = 0;
      for (const i of itens) {
        const ok = cabe(i), fixo = i.c.checked && !filtrando();
        if (ok) cabem++;
        i.e.hidden = !ok || (!fixo && n >= limite);
        if (!i.e.hidden) { vistos++; if (!fixo) n++; }
      }
      total.textContent = `${vistos} ${total.dataset.de} ${cabem}`;
      mais.hidden = vistos === cabem;
      contar();
    }
    const refazer = () => { limite = porVez(); mostrar(); };
    busca.addEventListener("input", refazer);
    busca.addEventListener("keydown", e => { if (e.key === "Enter") e.preventDefault(); }); // não envia o formulário
    area.addEventListener("change", refazer);
    mais.addEventListener("click", () => { limite += porVez(); mostrar(); });
    todas.addEventListener("click", () => { itens.filter(cabe).forEach(i => { i.c.checked = true; }); contar(); });
    nenhuma.addEventListener("click", () => { itens.forEach(i => { i.c.checked = false; }); mostrar(); busca.focus(); });
    bloco.addEventListener("change", e => { if (e.target.type === "checkbox") contar(); });
    filtro.hidden = false; conta.parentElement.hidden = false;
    bloco.append(barra);
    mostrar();
  }

  // Alteração em lote numa tabela: conta as marcadas e marca todas, inclusive as que ainda não estão à vista.
  function lote(form) {
    if (form.dataset.pronta) return;
    form.dataset.pronta = "sim";
    const caixas = [...form.querySelectorAll('tbody [type="checkbox"]')], barra = form.querySelector("[data-marcados]");
    const conta = barra.querySelector("[data-conta]"), todas = barra.querySelector("[data-todas]"), nenhuma = barra.querySelector("[data-nenhuma]");
    function contar() {
      const n = caixas.filter(c => c.checked).length;
      conta.textContent = n; nenhuma.hidden = !n; todas.hidden = n === caixas.length;
    }
    const marcar = sim => { caixas.forEach(c => { c.checked = sim; }); contar(); };
    todas.addEventListener("click", () => { marcar(true); nenhuma.focus(); });
    nenhuma.addEventListener("click", () => { marcar(false); todas.focus(); });
    form.addEventListener("change", contar);
    addEventListener("pageshow", contar); // voltar no navegador devolve as marcas
    barra.hidden = !caixas.length;
    contar();
  }

  // Vídeo: avisa o servidor da posição a cada 5 segundos e não deixa pular. Quem decide se foi assistido é o servidor.
  function acompanhar(form) {
    const v = form.querySelector("video"), barra = form.querySelector("progress"), pronto = form.querySelector("[data-pronto]"), erro = form.querySelector("[data-erro]");
    if (!barra) return;
    let visto = Number(form.dataset.visto), ultimo = 0, enviando = false;
    v.addEventListener("loadedmetadata", () => { if (visto > 5 && visto < v.duration - 5) v.currentTime = visto; });
    async function avisar() {
      if (enviando) return;
      enviando = true; ultimo = Date.now();
      try {
        const r = await fetch(form.dataset.video, { method: "POST", body: new URLSearchParams({ csrf: form.elements.csrf.value, pos: v.currentTime }), redirect: "error" });
        if (!r.ok) throw r.status;
        const d = await r.json();
        visto = Math.max(visto, d.visto); erro.hidden = true;
        barra.value = Math.min(100, visto / v.duration * 100);
        if (d.ok) pronto.hidden = false;
      } catch { erro.hidden = false; } finally { enviando = false; }
    }
    v.addEventListener("ratechange", () => { if (v.playbackRate > 1.5) v.playbackRate = 1.5; });
    v.addEventListener("seeking", () => { if (v.currentTime > visto + 8) v.currentTime = visto; });
    v.addEventListener("play", avisar);
    v.addEventListener("pause", avisar);
    v.addEventListener("ended", () => setTimeout(avisar, 1000));
    v.addEventListener("timeupdate", () => { if (!v.paused && Date.now() - ultimo > 5000) avisar(); });
  }

  // Depois de uma falha, devolve ao formulário o que a pessoa tinha digitado. Senha, arquivo e campo oculto ficam de fora.
  const guardar = f => {
    if (f.method !== "post") return;
    const d = [...f.elements].filter(e => e.name && !["password", "hidden", "file", "submit"].includes(e.type)).map(e => [e.name, e.value, ["checkbox", "radio"].includes(e.type) ? e.checked : null]);
    gravar(sessao, "envio", JSON.stringify({ de: location.pathname, para: f.action, d }));
  };
  function refazer() {
    const g = ler(sessao, "envio");
    if (!g) return;
    gravar(sessao, "envio", "");
    if (!document.querySelector("[data-refazer]")) return;
    const { de, para, d } = JSON.parse(g), f = [...document.forms].find(x => x.action === para && x.method === "post");
    if (de !== location.pathname || !f) return;
    for (const [nome, valor, marcado] of d) {
      const l = [...f.elements].filter(e => e.name === nome && e.type !== "hidden");
      if (marcado === null) { if (l[0]) l[0].value = valor; } else l.filter(e => e.value === valor).forEach(e => { e.checked = marcado; });
    }
    for (let p = f.closest("details"); p; p = p.parentElement.closest("details")) p.open = true;
  }

  function preparar() {
    refazer();
    document.querySelectorAll("form[data-video]").forEach(acompanhar);
    document.querySelectorAll("main tbody, main [data-lista]").forEach(limitar);
    document.querySelectorAll("[data-se]").forEach(depender);
    document.querySelectorAll("[data-sugerir]").forEach(sugerir);
    document.querySelectorAll("[data-pessoas]").forEach(escolher);
    document.querySelectorAll("[data-lote]").forEach(lote);
    document.querySelectorAll("[data-copiar]").forEach(b => { b.hidden = false; });
    const foco = ler(sessao, "foco");
    if (foco) { gravar(sessao, "foco", ""); document.querySelector(`form[data-auto] [name="${CSS.escape(foco)}"]`)?.focus(); }
  }

  document.addEventListener("click", async e => {
    const b = e.target.closest("[data-copiar]");
    if (!b) return;
    const campo = document.getElementById(b.dataset.copiar), nome = b.textContent;
    campo.select();
    try { await navigator.clipboard.writeText(campo.value); } catch { return; } // sem permissão, o texto fica selecionado
    b.textContent = b.dataset.feito; setTimeout(() => { b.textContent = nome; }, 2000);
  });

  document.addEventListener("change", e => {
    const f = e.target.closest("form[data-auto]");
    if (!f || !e.target.matches("select, [type=checkbox]")) return;
    gravar(sessao, "foco", e.target.name);
    const solto = f.elements[e.target.dataset.limpa];
    if (solto) solto.value = "";
    f.requestSubmit();
  });
  // Envio com arquivo: a resposta só vem depois do antivírus. Avisa e não deixa enviar duas vezes.
  function verificando(f) {
    const texto = document.getElementById("verificando");
    if (!texto || ![...f.querySelectorAll("[type=file]")].some(c => c.files.length)) return;
    f.append(texto.content.firstElementChild.cloneNode(true));
    const b = [...f.querySelectorAll("button")];
    b.forEach(x => { x.disabled = true; });
    f.setAttribute("aria-busy", "true");
    // voltar no navegador devolve a tela como estava
    addEventListener("pageshow", () => { f.removeAttribute("aria-busy"); f.querySelector(".verificando")?.remove(); b.forEach(x => { x.disabled = false; }); }, { once: true });
  }
  document.addEventListener("submit", e => { guardar(e.target); verificando(e.target); });
  document.addEventListener("pct:tela", preparar);
  preparar();
})();
