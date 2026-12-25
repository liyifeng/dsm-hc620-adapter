// Browser language support for the future DSM interface.
export const languages = {
  "zh-CN": {
    name: "简体中文",
    messages: {
      appName: "HC620 管理器",
      language: "语言",
      overview: "概览",
      enable: "启用",
      disable: "停用"
    }
  },
  "en": {
    name: "English",
    messages: {
      appName: "HC620 Manager",
      language: "Language",
      overview: "Overview",
      enable: "Enable",
      disable: "Disable"
    }
  }
};

const storageKey = "hc620-manager-language";
let current = "en";

export function setLanguage(language) {
  if (!Object.prototype.hasOwnProperty.call(languages, language)) return false;
  current = language;
  try { localStorage.setItem(storageKey, language); } catch {}
  return true;
}

export function getLanguage() {
  return current;
}

export function translate(key) {
  return languages[current].messages[key] ?? languages.en.messages[key] ?? key;
}

export function initLanguage() {
  let saved;
  try { saved = localStorage.getItem(storageKey); } catch {}
  if (Object.prototype.hasOwnProperty.call(languages, saved)) {
    current = saved;
  } else {
    const preferred = (navigator.language || "").toLowerCase();
    current = preferred === "zh" || preferred.startsWith("zh-cn") || preferred.startsWith("zh-sg") || preferred.includes("hans") ? "zh-CN" : "en";
  }
  return current;
}

// Populate a select element and notify the caller when the selection changes.
export function bindLanguageSelect(select, onChange) {
  select.replaceChildren();
  for (const [code, language] of Object.entries(languages)) {
    const option = document.createElement("option");
    option.value = code;
    option.textContent = language.name;
    select.appendChild(option);
  }
  select.value = current;
  select.addEventListener("change", () => {
    if (setLanguage(select.value) && onChange) onChange(current);
  });
}
