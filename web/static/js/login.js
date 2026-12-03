document.addEventListener("DOMContentLoaded", () => {
    const tabs = document.querySelectorAll(".auth-tab");
    const loginForm = document.getElementById("login-form");
    const registerForm = document.getElementById("register-form");

    if (!tabs.length || !loginForm || !registerForm) {
        return;
    }

    const switchTab = (target) => {
        tabs.forEach((tab) => {
            tab.classList.toggle("active", tab.dataset.tab === target);
        });

        const isRegister = target === "register";
        loginForm.hidden = isRegister;
        registerForm.hidden = !isRegister;
    };

    tabs.forEach((tab) => {
        tab.addEventListener("click", () => {
            switchTab(tab.dataset.tab);
        });
    });

    const params = new URLSearchParams(window.location.search);
    if (params.get("mode") === "register") {
        switchTab("register");
    }
});