// Small helpers for the Mangoamp site:
//  - mark the navigation entry that matches the current url, so a 404 or a
//    subpath visit still highlights the right link;
//  - add a copy button to every command block.
(function () {
  "use strict";

  var path = window.location.pathname.replace(/\/+$/, "") || "/";
  var links = document.querySelectorAll(".site-nav a");

  Array.prototype.forEach.call(links, function (link) {
    var target = new URL(link.href, window.location.origin).pathname.replace(/\/+$/, "") || "/";
    if (target !== "/" && (path === target || path.indexOf(target + "/") === 0)) {
      Array.prototype.forEach.call(links, function (other) {
        other.classList.remove("active");
        other.removeAttribute("aria-current");
      });
      link.classList.add("active");
      link.setAttribute("aria-current", "page");
    }
  });

  if (!navigator.clipboard) {
    return;
  }

  var blocks = document.querySelectorAll("pre.code");
  Array.prototype.forEach.call(blocks, function (block) {
    var button = document.createElement("button");
    button.className = "copy";
    button.type = "button";
    button.textContent = "copy";
    button.addEventListener("click", function () {
      var text = block.querySelector("code") ? block.querySelector("code").textContent : block.textContent;
      navigator.clipboard.writeText(text.replace(/\s+$/, "")).then(function () {
        button.textContent = "copied";
        window.setTimeout(function () {
          button.textContent = "copy";
        }, 1400);
      });
    });
    block.appendChild(button);
  });
})();
