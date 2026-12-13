
import { initializeApp } from "https://www.gstatic.com/firebasejs/10.14.1/firebase-app.js";

import {
  getAuth,
  signInWithEmailAndPassword,
  signOut,
  onAuthStateChanged,
} from "https://www.gstatic.com/firebasejs/10.14.1/firebase-auth.js";

// --------------------------------------------------
// 1. Firebase configuration
// --------------------------------------------------

const firebaseConfig = {
  apiKey: "AIzaSyB4Cbk8BX93NX6OzZaIM7RVGu7XhW2JfF0",
  authDomain: "boibritto-dev.firebaseapp.com",
  projectId: "boibritto-dev",
  appId: "1:696016168694:web:75c06814f386542db72ed7",
};

const DEFAULT_API = "https://api.boibritto.com/api/v1";

const app = initializeApp(firebaseConfig);
const auth = getAuth(app);

const $ = (id) => document.getElementById(id);

// The ID of the book currently selected by the admin.
let selectedBookId = null;

let previewTimer = null;

// --------------------------------------------------
// 2. General helpers
// --------------------------------------------------

function setStatus(element, type, message) {
  element.className = "status" + (type ? " " + type : "");
  element.textContent = message || "";
  element.hidden = !message;
}

function apiBase() {
  return $("apiBase").value.trim().replace(/\/+$/, "");
}

function friendlyAuthError(code) {
  switch (code) {
    case "auth/invalid-credential":
    case "auth/wrong-password":
    case "auth/user-not-found":
      return "Wrong email or password.";

    case "auth/invalid-email":
      return "That doesn't look like a valid email.";

    case "auth/too-many-requests":
      return "Too many attempts. Try again in a few minutes.";

    case "auth/network-request-failed":
      return "Network error. Check your connection.";

    default:
      return "Sign-in failed (" + (code || "unknown error") + ").";
  }
}

// --------------------------------------------------
// 3. API helper
// --------------------------------------------------

async function api(method, path, body) {
  const user = auth.currentUser;

  if (!user) {
    throw new Error("Please sign in first.");
  }

  const token = await user.getIdToken();

  let response;

  try {
    response = await fetch(apiBase() + path, {
      method,

      headers: {
        Authorization: "Bearer " + token,

        ...(body
          ? { "Content-Type": "application/json" }
          : {}),
      },

      body: body ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new Error(
      "Couldn't reach the API. Check the API URL and CORS configuration."
    );
  }

  let payload = null;

  try {
    payload = await response.json();
  } catch {
    // The response may have no JSON body.
  }

  if (!response.ok) {
    const message =
      payload?.error?.message ||
      payload?.message ||
      "Request failed.";

    if (response.status === 401) {
      throw new Error("Your sign-in token was rejected. Sign in again.");
    }

    if (response.status === 403) {
      throw new Error("This account does not have admin permission.");
    }

    if (response.status === 404) {
      throw new Error("The requested resource was not found.");
    }

    if (response.status === 429) {
      throw new Error("Too many requests. Please wait and try again.");
    }

    throw new Error(message + " (HTTP " + response.status + ")");
  }

  // Your API uses a { data: ... } response envelope.
  return payload && Object.hasOwn(payload, "data")
    ? payload.data
    : payload;
}

// --------------------------------------------------
// 4. Normalize book data
// --------------------------------------------------

function normalizeBook(raw) {
  return {
    id: raw.id ?? raw.ID,
    title: raw.title ?? raw.Title ?? "",
    author: raw.author ?? raw.Author ?? "",
    owner: raw.owner_name ?? raw.OwnerName ?? "",
    cover: raw.cover_url ?? raw.CoverURL ?? "",
  };
}

// --------------------------------------------------
// 5. Render selected book
// --------------------------------------------------

function renderBook(raw) {
  const book = normalizeBook(raw);

  $("bookPanel").hidden = false;
  $("selectionHint").hidden = true;

  $("bookTitle").textContent = book.title || "(untitled)";

  $("bookMeta").textContent = [
    book.author && "by " + book.author,
    book.owner && "listed by " + book.owner,
    "ID " + book.id,
  ]
    .filter(Boolean)
    .join(" · ");

  const image = $("currentCover");

  image.referrerPolicy = "no-referrer";
  image.onerror = () => {
    image.hidden = true;
  };

  if (book.cover) {
    image.hidden = false;
    image.src = book.cover;
    $("currentCoverUrl").textContent = book.cover;
  } else {
    image.hidden = true;
    image.removeAttribute("src");
    $("currentCoverUrl").textContent = "No cover set.";
  }

  $("coverUrl").value = book.cover || "";

  updatePreview();

  $("setBtn").disabled = false;

  return book;
}

// --------------------------------------------------
// 6. Clear selected book
// --------------------------------------------------

function clearSelectedBook() {
  selectedBookId = null;

  $("bookPanel").hidden = true;
  $("selectionHint").hidden = false;

  $("coverUrl").value = "";
  $("setBtn").disabled = true;

  $("currentCover").removeAttribute("src");
  $("preview").removeAttribute("src");
  $("preview").hidden = true;

  $("previewNote").textContent = "Paste a URL to preview it.";

  setStatus($("coverStatus"), "", "");
}

// --------------------------------------------------
// 7. Search books by title or author
// --------------------------------------------------

async function searchBooks() {
  const query = $("searchQuery").value.trim();

  if (!query) {
    setStatus($("searchStatus"), "error", "Enter a book title or author.");
    return;
  }

  // A new search must not leave an old book selected.
  clearSelectedBook();

  $("searchBtn").disabled = true;
  $("searchResults").replaceChildren();

  setStatus($("searchStatus"), "info", "Searching books...");

  try {
    const result = await api(
      "GET",
      "/books?q=" + encodeURIComponent(query)
    );

    // GET /books returns:
    // { data: { books: [...], next_cursor: ... } }
    const books = Array.isArray(result?.books)
      ? result.books
      : [];

    if (books.length === 0) {
      setStatus(
        $("searchStatus"),
        "info",
        "No matching books found."
      );
      return;
    }

    setStatus(
      $("searchStatus"),
      "ok",
      books.length + " result(s) found. Select a book below."
    );

    renderSearchResults(books);

  } catch (error) {
    setStatus($("searchStatus"), "error", error.message);
  } finally {
    $("searchBtn").disabled = false;
  }
}

// --------------------------------------------------
// 8. Display search results
// --------------------------------------------------

function renderSearchResults(books) {
  const container = $("searchResults");

  container.replaceChildren();

  books.forEach((rawBook) => {
    const book = normalizeBook(rawBook);

    const button = document.createElement("button");
    button.type = "button";
    button.className = "result-item";

    const image = document.createElement("img");
    image.alt = "Book cover";
    image.referrerPolicy = "no-referrer";

    if (book.cover) {
      image.src = book.cover;
      image.onerror = () => {
        image.hidden = true;
      };
    } else {
      image.hidden = true;
    }

    const info = document.createElement("span");
    info.className = "result-info";

    const title = document.createElement("span");
    title.className = "result-title";
    title.textContent = book.title || "(untitled)";

    const meta = document.createElement("span");
    meta.className = "result-meta";

    meta.textContent =
      (book.author || "Unknown author") +
      " · ID " +
      book.id;

    info.append(title, meta);
    button.append(image, info);

    button.addEventListener("click", () => {
      selectBook(book.id);
    });

    container.appendChild(button);
  });
}

// --------------------------------------------------
// 9. Select a book
// --------------------------------------------------

async function selectBook(bookId) {
  if (!Number.isInteger(Number(bookId)) || Number(bookId) <= 0) {
    setStatus($("coverStatus"), "error", "Invalid book ID.");
    return;
  }

  $("searchFields").disabled = true;

  clearSelectedBook();

  setStatus(
    $("coverStatus"),
    "info",
    "Loading selected book..."
  );

  try {
    // Fetch the complete book record using its ID.
    const rawBook = await api(
      "GET",
      "/books/" + encodeURIComponent(bookId)
    );

    const book = renderBook(rawBook);

    selectedBookId = Number(book.id);

    setStatus(
      $("coverStatus"),
      "ok",
      "Selected: " + (book.title || "Book") + ". You can now update its cover."
    );

  } catch (error) {
    clearSelectedBook();
    setStatus($("coverStatus"), "error", error.message);

  } finally {
    $("searchFields").disabled = false;
  }
}

// --------------------------------------------------
// 10. Cover image preview
// --------------------------------------------------

function updatePreview() {
  const url = $("coverUrl").value.trim();

  const image = $("preview");
  const note = $("previewNote");

  if (!url) {
    image.hidden = true;
    image.removeAttribute("src");
    note.textContent = "Paste a URL to preview it.";
    return;
  }

  note.textContent = "Loading preview...";

  image.onload = () => {
    image.hidden = false;
    note.textContent = "Preview loaded.";
  };

  image.onerror = () => {
    image.hidden = true;
    note.textContent =
      "Couldn't load that image. Check the URL; some hosts block hotlinking.";
  };

  image.referrerPolicy = "no-referrer";
  image.src = url;
}

// --------------------------------------------------
// 11. Update cover URL
// --------------------------------------------------

async function updateCover(event) {
  event.preventDefault();

  const status = $("coverStatus");
  const url = $("coverUrl").value.trim();

  if (!selectedBookId) {
    setStatus(
      status,
      "error",
      "Search for a book and select it first."
    );
    return;
  }

  let parsedURL;

  try {
    parsedURL = new URL(url);
  } catch {
    setStatus(
      status,
      "error",
      "Enter a valid image URL, e.g. https://example.com/cover.jpg"
    );
    return;
  }

  if (
    parsedURL.protocol !== "https:" &&
    parsedURL.protocol !== "http:"
  ) {
    setStatus(
      status,
      "error",
      "The URL must start with https:// or http://."
    );
    return;
  }

  if (
    parsedURL.protocol === "http:" &&
    !confirm("This URL uses plain HTTP. Continue anyway?")
  ) {
    return;
  }

  const id = selectedBookId;

  $("setBtn").disabled = true;

  setStatus(status, "info", "Updating book cover...");

  try {
    const updated = await api(
      "PATCH",
      "/admin/books/" + id + "/cover",
      {
        cover_url: url,
      }
    );

    const book = renderBook(updated);

    selectedBookId = Number(book.id ?? id);

    setStatus(
      status,
      "ok",
      "Cover updated successfully for \"" +
        (book.title || "book " + id) +
        "\"."
    );

  } catch (error) {
    setStatus(status, "error", error.message);

  } finally {
    $("setBtn").disabled = !selectedBookId;
  }
}

// --------------------------------------------------
// 12. Firebase authentication
// --------------------------------------------------

onAuthStateChanged(auth, (user) => {
  $("signedOut").hidden = !!user;
  $("signedIn").hidden = !user;

  $("who").textContent = user ? user.email : "";

  $("searchFields").disabled = !user;
  $("coverFields").disabled = !user;

  if (!user) {
    clearSelectedBook();

    $("searchResults").replaceChildren();
    $("searchQuery").value = "";

    setStatus($("searchStatus"), "", "");
    setStatus($("coverStatus"), "", "");
  }
});

// Sign in
$("signInForm").addEventListener("submit", async (event) => {
  event.preventDefault();

  $("signInBtn").disabled = true;

  setStatus(
    $("authStatus"),
    "info",
    "Signing in..."
  );

  try {
    await signInWithEmailAndPassword(
      auth,
      $("email").value.trim(),
      $("password").value
    );

    $("password").value = "";

    setStatus($("authStatus"), "", "");

  } catch (error) {
    setStatus(
      $("authStatus"),
      "error",
      friendlyAuthError(error.code)
    );

  } finally {
    $("signInBtn").disabled = false;
  }
});

// Sign out
$("signOutBtn").addEventListener("click", async () => {
  try {
    await signOut(auth);
  } catch (error) {
    setStatus($("authStatus"), "error", error.message);
  }
});

// --------------------------------------------------
// 13. Event listeners
// --------------------------------------------------

$("searchBtn").addEventListener("click", searchBooks);

$("searchQuery").addEventListener("keydown", (event) => {
  if (event.key === "Enter") {
    event.preventDefault();
    searchBooks();
  }
});

// Clear selected book when the search query changes.
$("searchQuery").addEventListener("input", () => {
  clearSelectedBook();
  $("searchResults").replaceChildren();
  setStatus($("searchStatus"), "", "");
});

// Update preview after the admin changes the URL.
$("coverUrl").addEventListener("input", () => {
  clearTimeout(previewTimer);

  previewTimer = setTimeout(updatePreview, 400);
});

// Submit cover update.
$("coverForm").addEventListener("submit", updateCover);

// --------------------------------------------------
// 14. API settings
// --------------------------------------------------

$("apiBase").value =
  localStorage.getItem("apiBase") || DEFAULT_API;

$("apiBase").addEventListener("change", () => {
  localStorage.setItem("apiBase", $("apiBase").value.trim());
});
