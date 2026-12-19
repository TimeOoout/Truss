/* Truss docs theme: light/dark switch, stored in localStorage. */
(function () {
  "use strict";

  var root = document.documentElement;
  var theme = root.getAttribute("data-truss-theme") === "dark" ? "dark" : "light";
  var buttons = Array.prototype.slice.call(
    document.querySelectorAll("button[data-truss-theme]")
  );
  var media = window.matchMedia
    ? window.matchMedia("(prefers-color-scheme: dark)")
    : null;

  function savedTheme() {
    try {
      return window.localStorage.getItem("truss-theme");
    } catch (error) {
      return null;
    }
  }

  function apply(next, persist) {
    theme = next === "dark" ? "dark" : "light";
    root.setAttribute("data-truss-theme", theme);
    if (document.body) {
      document.body.setAttribute(
        "data-md-color-scheme",
        theme === "dark" ? "slate" : "default"
      );
    }
    buttons.forEach(function (button) {
      var selected = button.getAttribute("data-truss-theme") === theme;
      button.setAttribute("aria-pressed", selected ? "true" : "false");
    });
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
      meta.setAttribute("content", theme === "dark" ? "#0b1526" : "#f7fafd");
    }
    if (persist) {
      try {
        window.localStorage.setItem("truss-theme", theme);
      } catch (error) {
        /* Private contexts may block storage; the switch still works for this page. */
      }
    }
  }

  apply(theme, false);

  buttons.forEach(function (button) {
    button.addEventListener("click", function () {
      apply(button.getAttribute("data-truss-theme"), true);
    });
  });

  if (media) {
    var followSystem = function (event) {
      if (!savedTheme()) {
        apply(event.matches ? "dark" : "light", false);
      }
    };
    if (media.addEventListener) {
      media.addEventListener("change", followSystem);
    } else if (media.addListener) {
      media.addListener(followSystem);
    }
  }
})();
