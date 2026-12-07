(function () {
  // htmx: pokazuj odpowiedzi 401/422/429 (modal z kodem, błędy walidacji)
  htmx.config.responseHandling = [
    { code: "204", swap: false },
    { code: "[23]..", swap: true },
    { code: "401|422|429", swap: true, error: false },
    { code: "[45]..", swap: false, error: true },
  ];

  var modal = document.getElementById("modal");
  function closeModal() { if (modal.open) modal.close(); }
  function toast(msg) {
    var t = document.getElementById("toast");
    t.textContent = msg; t.classList.add("show");
    setTimeout(function () { t.classList.remove("show"); }, 2200);
  }

  document.body.addEventListener("htmx:afterSwap", function (e) {
    if (e.detail.target && e.detail.target.id === "modal-body") {
      if (!modal.open) modal.showModal();
      var first = modal.querySelector("[autofocus], input:not([type=hidden])");
      if (first) first.focus();
    }
  });
  document.body.addEventListener("zamknijModal", closeModal);
  document.body.addEventListener("htmx:responseError", function () { toast("Coś poszło nie tak. Spróbuj ponownie."); });
  document.body.addEventListener("htmx:sendError", function () { toast("Brak połączenia z serwerem."); });

  // po zmianie trybu admina / zakończeniu odświeżania – przeładuj widok aktualnej listy
  document.body.addEventListener("odswiezListe", function () {
    var lv = document.getElementById("list-view");
    if (lv && lv.dataset.listId) htmx.ajax("GET", "/lists/" + lv.dataset.listId, { target: "#list-view", swap: "outerHTML" });
  });

  // podświetlenie aktywnej osoby w pasku list (także po przełączeniu przez HTMX)
  function syncChips() {
    var lv = document.getElementById("list-view");
    if (!lv || !lv.dataset.listId) return;
    document.querySelectorAll(".chips .chip").forEach(function (c) {
      var on = c.getAttribute("hx-get") === "/lists/" + lv.dataset.listId;
      c.classList.toggle("active", on);
      if (on) c.setAttribute("aria-current", "page"); else c.removeAttribute("aria-current");
    });
  }
  document.body.addEventListener("htmx:afterSettle", syncChips);
  document.body.addEventListener("htmx:historyRestore", syncChips);
  syncChips();

  modal.addEventListener("click", function (e) {
    if (e.target === modal || e.target.hasAttribute("data-close")) closeModal();
  });

  // pola kodu PIN: automatyczne przeskakiwanie, wklejanie, autosubmit
  document.addEventListener("input", function (e) {
    var box = e.target.closest(".pin-box");
    if (!box) return;
    box.value = box.value.replace(/\D/g, "").slice(0, 1);
    var wrap = box.closest("[data-pin]"), boxes = [].slice.call(wrap.querySelectorAll(".pin-box"));
    if (box.value && boxes.indexOf(box) < 3) boxes[boxes.indexOf(box) + 1].focus();
    var pin = boxes.map(function (b) { return b.value; }).join("");
    wrap.querySelector("input[name=pin]").value = pin;
    if (pin.length === 4) wrap.closest("form").requestSubmit();
  });
  document.addEventListener("keydown", function (e) {
    var box = e.target.closest && e.target.closest(".pin-box");
    if (!box || e.key !== "Backspace" || box.value) return;
    var boxes = [].slice.call(box.closest("[data-pin]").querySelectorAll(".pin-box")), i = boxes.indexOf(box);
    if (i > 0) boxes[i - 1].focus();
  });
  document.addEventListener("paste", function (e) {
    var box = e.target.closest && e.target.closest(".pin-box");
    if (!box) return;
    var digits = (e.clipboardData.getData("text") || "").replace(/\D/g, "").slice(0, 4);
    if (digits.length < 2) return;
    e.preventDefault();
    var boxes = box.closest("[data-pin]").querySelectorAll(".pin-box");
    digits.split("").forEach(function (d, i) { boxes[i].value = d; });
    boxes[Math.min(digits.length, 4) - 1].dispatchEvent(new Event("input", { bubbles: true }));
  });

  // kopiowanie linku do listy
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-copy-link]");
    if (!b) return;
    var link = location.origin + b.getAttribute("data-copy-link");
    (navigator.clipboard ? navigator.clipboard.writeText(link) : Promise.reject()).then(
      function () { toast("Link skopiowany ✔"); },
      function () { window.prompt("Skopiuj link:", link); }
    );
  });

  // miniatury: resize.xyz → (błąd lub 4 s bez odpowiedzi) → oryginał → symbol zastępczy
  function fallback(img) {
    if (!img.dataset.orig || (img.complete && img.naturalWidth > 0)) return;
    if (img.src !== img.dataset.orig && !img.dataset.tried) {
      img.dataset.tried = "1"; img.src = img.dataset.orig; watch(img); return;
    }
    var ph = document.createElement("span");
    ph.className = "ph"; ph.innerHTML = "🎁<small>Brak zdjęcia</small>";
    img.replaceWith(ph);
  }
  function watch(img) {
    setTimeout(function () { if (img.isConnected) fallback(img); }, 4000);
  }
  function scan(root) {
    root.querySelectorAll("img[data-orig]").forEach(function (img) {
      if (img.complete && img.naturalWidth === 0 && img.src) fallback(img); // błąd przed startem skryptu
      else if (!img.complete) watch(img);
    });
  }
  document.addEventListener("error", function (e) {
    if (e.target instanceof HTMLImageElement) fallback(e.target);
  }, true);
  document.addEventListener("DOMContentLoaded", function () { scan(document); });
  document.body.addEventListener("htmx:afterSettle", function (e) { scan(e.target || document); });
})();
