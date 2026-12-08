(() => {
  "use strict";

  const doc = document.documentElement;
  const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
  const scrollBehavior = () => (reduceMotion.matches ? "auto" : "smooth");

  /* Header state ---------------------------------------------------------- */

  const header = document.querySelector("[data-site-header]");
  let lastScrollState = false;

  const updateHeader = () => {
    if (!header) return;
    const scrolled = window.scrollY > 12;
    if (scrolled !== lastScrollState) {
      header.classList.toggle("is-scrolled", scrolled);
      lastScrollState = scrolled;
    }
  };

  updateHeader();
  window.addEventListener("scroll", updateHeader, { passive: true });

  /* Mobile navigation ----------------------------------------------------- */

  const menuToggle = document.querySelector("[data-menu-toggle]");
  const mobileMenu = document.querySelector("[data-mobile-menu]");
  const openIcon = document.querySelector("[data-menu-open-icon]");
  const closeIcon = document.querySelector("[data-menu-close-icon]");

  if (menuToggle && mobileMenu) {
    const setMenuOpen = (open, restoreFocus = false) => {
      menuToggle.setAttribute("aria-expanded", String(open));
      menuToggle.setAttribute("aria-label", open ? "Close navigation menu" : "Open navigation menu");
      mobileMenu.hidden = !open;
      mobileMenu.classList.toggle("hidden", !open);
      document.body.classList.toggle("nav-open", open);

      if (openIcon) openIcon.classList.toggle("hidden", open);
      if (closeIcon) closeIcon.classList.toggle("hidden", !open);

      if (open) {
        const firstLink = mobileMenu.querySelector("a");
        if (firstLink) firstLink.focus({ preventScroll: true });
      } else if (restoreFocus) {
        menuToggle.focus({ preventScroll: true });
      }
    };

    setMenuOpen(false);

    menuToggle.addEventListener("click", () => {
      setMenuOpen(menuToggle.getAttribute("aria-expanded") !== "true", false);
    });

    mobileMenu.addEventListener("click", (event) => {
      if (event.target.closest("a")) setMenuOpen(false, false);
    });

    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && menuToggle.getAttribute("aria-expanded") === "true") {
        setMenuOpen(false, true);
      }
    });

    window.addEventListener("resize", () => {
      if (window.innerWidth >= 1024 && menuToggle.getAttribute("aria-expanded") === "true") {
        setMenuOpen(false, false);
      }
    });
  }

  /* Kigali clock ---------------------------------------------------------- */

  const clocks = document.querySelectorAll("[data-kigali-time]");
  if (clocks.length) {
    let formatter;
    try {
      formatter = new Intl.DateTimeFormat("en-GB", {
        timeZone: "Africa/Kigali",
        hour: "2-digit",
        minute: "2-digit",
        hourCycle: "h23",
      });
    } catch {
      formatter = null;
    }

    const updateClocks = () => {
      if (!formatter) return;
      const now = new Date();
      const time = formatter.format(now);
      clocks.forEach((clock) => {
        clock.textContent = time;
        clock.setAttribute("datetime", now.toISOString());
      });
    };

    updateClocks();
    window.setInterval(updateClocks, 30000);
  }

  /* Reveal on scroll ------------------------------------------------------ */

  const revealItems = Array.from(document.querySelectorAll("[data-reveal]"));
  if (revealItems.length) {
    if (!reduceMotion.matches && "IntersectionObserver" in window) {
      doc.classList.add("reveal-ready");
      const revealObserver = new IntersectionObserver(
        (entries) => {
          entries.forEach((entry) => {
            if (!entry.isIntersecting) return;
            entry.target.classList.add("is-revealed");
            revealObserver.unobserve(entry.target);
          });
        },
        { threshold: 0.1, rootMargin: "0px 0px -7% 0px" }
      );
      revealItems.forEach((item) => revealObserver.observe(item));
    } else {
      revealItems.forEach((item) => item.classList.add("is-revealed"));
    }
  }

  /* FAQ: keep a single answer open --------------------------------------- */

  const faqItems = Array.from(document.querySelectorAll(".faq-item"));
  faqItems.forEach((item) => {
    item.addEventListener("toggle", () => {
      if (!item.open) return;
      faqItems.forEach((other) => {
        if (other !== item) other.open = false;
      });
    });
  });

  /* Booking prefill ------------------------------------------------------- */

  const serviceSelect = document.getElementById("service_type");
  const destinationInput = document.getElementById("destination");

  document.querySelectorAll("[data-service-preselect]").forEach((trigger) => {
    trigger.addEventListener("click", () => {
      const value = trigger.getAttribute("data-service-preselect");
      if (!serviceSelect || !value) return;
      const exists = Array.from(serviceSelect.options).some((option) => option.value === value);
      if (exists) serviceSelect.value = value;
    });
  });

  document.querySelectorAll("[data-destination-preselect]").forEach((trigger) => {
    trigger.addEventListener("click", () => {
      const value = trigger.getAttribute("data-destination-preselect");
      if (destinationInput && value) destinationInput.value = value;
    });
  });

  /* HTMX booking partials ------------------------------------------------ */

  const bookingShell = document.getElementById("booking-form-shell");
  const swapStatuses = new Set([400, 403, 409, 413, 422, 429]);

  document.body.addEventListener("htmx:beforeRequest", (event) => {
    if (event.detail.elt && event.detail.elt.closest && event.detail.elt.closest("[data-booking-form]")) {
      bookingShell?.setAttribute("aria-busy", "true");
    }
  });

  document.body.addEventListener("htmx:afterRequest", (event) => {
    if (event.detail.elt && event.detail.elt.closest && event.detail.elt.closest("[data-booking-form]")) {
      bookingShell?.removeAttribute("aria-busy");
    }
  });

  document.body.addEventListener("htmx:beforeSwap", (event) => {
    const status = event.detail.xhr ? event.detail.xhr.status : 0;
    if (swapStatuses.has(status)) {
      event.detail.shouldSwap = true;
      event.detail.isError = false;
    }
  });

  document.body.addEventListener("htmx:afterSwap", (event) => {
    if (!bookingShell || event.detail.target !== bookingShell) return;

    const successPanel = bookingShell.querySelector("[data-success-panel]");
    if (successPanel) {
      successPanel.focus({ preventScroll: true });
      successPanel.scrollIntoView({ behavior: scrollBehavior(), block: "center" });
      return;
    }

    const invalidField = bookingShell.querySelector('[aria-invalid="true"]');
    if (invalidField) {
      invalidField.focus({ preventScroll: true });
      invalidField.scrollIntoView({ behavior: scrollBehavior(), block: "center" });
      return;
    }

    const alert = bookingShell.querySelector('[role="alert"]');
    if (alert) {
      alert.setAttribute("tabindex", "-1");
      alert.focus({ preventScroll: true });
      alert.scrollIntoView({ behavior: scrollBehavior(), block: "center" });
    }
  });

  /* Copy booking reference ----------------------------------------------- */

  document.body.addEventListener("click", async (event) => {
    const button = event.target.closest("[data-copy-reference]");
    if (!button) return;

    const reference = document.querySelector("[data-booking-reference]");
    if (!reference) return;

    const value = reference.textContent.trim();
    if (!value) return;

    let copied = false;
    try {
      await navigator.clipboard.writeText(value);
      copied = true;
    } catch {
      const selection = window.getSelection();
      if (selection) {
        const range = document.createRange();
        range.selectNodeContents(reference);
        selection.removeAllRanges();
        selection.addRange(range);
        try {
          copied = document.execCommand("copy");
        } catch {
          copied = false;
        }
        selection.removeAllRanges();
      }
    }

    const label = button.querySelector("[data-copy-label]");
    if (label && copied) {
      const previous = label.textContent;
      label.textContent = "Copied";
      window.setTimeout(() => {
        label.textContent = previous;
      }, 2000);
    }
  });
})();
