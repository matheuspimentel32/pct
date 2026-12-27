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

  function preparar() {
    document.querySelectorAll("main tbody, main [data-lista]").forEach(limitar);
    document.querySelectorAll("[data-se]").forEach(depender);
    document.querySelectorAll("[data-pessoas]").forEach(escolher);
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
  document.addEventListener("pct:tela", preparar);
  preparar();
})();
