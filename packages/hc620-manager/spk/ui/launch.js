const url = new URL(window.location.href);
url.protocol = "https:";
url.port = "18443";
url.pathname = "/";
url.search = "";
url.hash = "";
document.getElementById("open").href = url.href;
window.location.replace(url.href);
