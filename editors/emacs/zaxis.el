;;; zaxis.el --- Find code people published on the web, with its license  -*- coding: utf-8; lexical-binding: t; -*-

;; Version: 0.1.0
;; Package-Requires: ((emacs "27.1"))
;; Keywords: tools, convenience
;; SPDX-License-Identifier: MIT

;;; Commentary:

;; Ask a coding question and pick from real snippets on Stack Overflow,
;; GitHub, documentation, tutorials and blogs, each with its source, author
;; and license.  Nothing here generates code: the `zaxis' program finds it,
;; and this file only shows it.
;;
;;   M-x zaxis RET how do I reverse a list RET
;;
;; The results open in two windows at the bottom of the frame: the list, and
;; the selected code beside it.  RET inserts the code below point, n/p move,
;; y copies, o opens the page it came from, L switches the license filter,
;; SPC/DEL scroll the code, q closes.

;;; Code:

(require 'cl-lib)
(require 'subr-x)
(require 'json)

(defgroup zaxis nil
  "Find code people published on the web, with its license."
  :group 'tools
  :prefix "zaxis-")

(defcustom zaxis-command "zaxis"
  "How to run the zaxis program.
A program name on `exec-path', a full path, or a list such as
\(\"go\" \"run\" \"/path/to/z-axis/cmd/zaxis\")."
  :type '(choice string (repeat string)))

(defcustom zaxis-license "any"
  "Licenses shown when the picker opens.
\"any\", \"permissive\" (public domain and permissive), \"known\", a
kind such as \"share-alike\", or SPDX ids like \"MIT,Apache-2.0\"."
  :type 'string)

(defcustom zaxis-limit 30
  "Most results from a search."
  :type 'integer)

(defcustom zaxis-credit 'auto
  "When to put a one-line credit comment above inserted code.
`auto' adds it only when the license asks for credit (Stack Overflow's
CC BY-SA, copyleft and unknown licenses), not for public-domain or
permissive code such as MIT.  `always' or `never'."
  :type '(choice (const auto) (const always) (const never)))

(defcustom zaxis-web nil
  "Also search docs, tutorials and blogs.
t uses a search engine (DuckDuckGo unless zaxis is set up for another),
or name one: \"duckduckgo\", \"searxng\", \"brave\", or \"claude\" (an
AI model, optional).  zaxis copies the code from the pages itself."
  :type '(choice (const :tag "No" nil) (const :tag "Yes" t) (string :tag "Engine")))

(defcustom zaxis-context t
  "Fit searches to the buffer, without AI.
zaxis reads which libraries the code near point uses and which function
point is in.  The code stays on your computer; at most a library's name
goes into a search."
  :type 'boolean)

(defcustom zaxis-local-model nil
  "\"I'm stuck here\" (`zaxis-stuck'), an optional AI mode.
A model running on your own computer (Ollama, LM Studio or
llama-server) reads the code around point and your question, and puts
the snippets that fit your code first.  It never writes code, and your
code goes only to that model.  nil: off.  t: the default model.  A
string: the model's name, such as \"qwen2.5-coder:7b\"."
  :type '(choice (const :tag "Off" nil) (const :tag "Default model" t) (string :tag "Model")))

(defcustom zaxis-local-model-url nil
  "The local model's OpenAI-compatible API, or nil for Ollama's.
Ollama: http://localhost:11434/v1, LM Studio: http://localhost:1234/v1,
llama-server: http://localhost:8080/v1.  It must be this computer or
your own network."
  :type '(choice (const :tag "Ollama" nil) string))

(defcustom zaxis-local-model-timeout 20
  "Seconds to wait for the local model at each step."
  :type 'integer)

(defface zaxis-model '((t :inherit font-lock-doc-face))
  "The local model's words in `zaxis-stuck': never part of the code.")

(defface zaxis-free '((t :inherit success))
  "License kinds that ask little: public domain and permissive.")
(defface zaxis-share '((t :inherit warning))
  "License kinds with conditions: share-alike and weak copyleft.")
(defface zaxis-restricted '((t :inherit error))
  "Copyleft code, and code with no license.")
(defface zaxis-unknown '((t :inherit shadow))
  "Code whose license isn't known.")
(defface zaxis-prose '((t :inherit shadow))
  "The author's own words around the code.")

(defconst zaxis--license-cycle '("any" "permissive" "known"))

(defconst zaxis--kind-faces
  '(("public-domain" . zaxis-free) ("permissive" . zaxis-free)
    ("weak-copyleft" . zaxis-share) ("share-alike" . zaxis-share)
    ("copyleft" . zaxis-restricted) ("none" . zaxis-restricted)))

(cl-defstruct (zaxis--session (:constructor zaxis--make-session))
  query lang license credit target marker fetch stuck report
  items errors loading (token 0) process closed shown
  list-buf prev-buf list-win prev-win)

(defvar zaxis--last nil "The picker opened last, for tests and commands.")
(defvar-local zaxis--this nil "The picker this buffer belongs to.")

;;; Running zaxis

(defun zaxis--command ()
  (if (stringp zaxis-command) (list zaxis-command) (copy-sequence zaxis-command)))

(defun zaxis--args (query lang license &optional cursor stuck)
  "The arguments of `zaxis search' for QUERY in LANG under LICENSE.
With CURSOR, the buffer goes to zaxis on stdin to fit the results.
With STUCK, the local model reads it too (see `zaxis-stuck')."
  (append (list "search" "--json"
                "--limit" (number-to-string zaxis-limit)
                "--license" license)
          (when (and lang (not (string-empty-p lang))) (list "--lang" lang))
          (cond ((stringp zaxis-web) (list "--engine" zaxis-web))
                (zaxis-web (list "--web")))
          (when cursor (list "--context" "-" "--cursor" (number-to-string cursor)))
          (when stuck
            (append (list "--stuck") (zaxis--model-args)
                    (when (and (integerp zaxis-local-model-timeout) (> zaxis-local-model-timeout 0))
                      (list "--model-timeout" (format "%ds" zaxis-local-model-timeout)))))
          (list "--" query)))

(defun zaxis--model-args ()
  "The local model's address and name, as zaxis takes them."
  (append (when (stringp zaxis-local-model-url) (list "--model-url" zaxis-local-model-url))
          (when (stringp zaxis-local-model) (list "--model" zaxis-local-model))))

(defun zaxis--warm ()
  "Load the local model in the background while the question is typed.
A first load from disk can be slow."
  (ignore-errors
    (make-process :name "zaxis-warm" :noquery t :connection-type 'pipe
                  :command (append (zaxis--command) (list "check-model" "--json") (zaxis--model-args))
                  :buffer nil :sentinel #'ignore)))

(defun zaxis--parse (text)
  (if (fboundp 'json-parse-string)
      (json-parse-string text :object-type 'alist :array-type 'list
                         :null-object nil :false-object nil)
    (let ((json-object-type 'alist) (json-array-type 'list) (json-false nil))
      (json-read-from-string text))))

(defun zaxis--fetch (args code callback)
  "Run zaxis with ARGS, CODE on its stdin, and call CALLBACK when it's done.
CALLBACK gets the decoded result, or nil and a message.  Returns the
process, or nil when zaxis couldn't start."
  (let* ((cmd (append (zaxis--command) args))
         (out (generate-new-buffer " *zaxis-out*"))
         (err (generate-new-buffer " *zaxis-err*"))
         (err-pipe (make-pipe-process :name "zaxis-stderr" :buffer err :noquery t
                                      :coding 'utf-8-unix :sentinel #'ignore))
         proc)
    (condition-case e
        (setq proc (make-process
                    :name "zaxis" :buffer out :command cmd :noquery t
                    :coding 'utf-8-unix :connection-type 'pipe :stderr err-pipe
                    :sentinel (lambda (p _event)
                                (when (memq (process-status p) '(exit signal))
                                  (zaxis--finish p out err callback)))))
      (error
       (delete-process err-pipe)
       (kill-buffer out)
       (kill-buffer err)
       (funcall callback nil (format "couldn't run %s (%s). Set `zaxis-command'"
                                     (car cmd) (error-message-string e)))))
    (when proc
      (when code (process-send-string proc code))
      (process-send-eof proc))
    proc))

(defun zaxis--finish (proc out err callback)
  (let ((ep (get-buffer-process err)))
    (when ep (accept-process-output ep 0.05)))
  (let ((status (process-exit-status proc)) result msg)
    (if (and (eq (process-status proc) 'exit) (= status 0))
        (condition-case nil
            (setq result (zaxis--parse (with-current-buffer out (buffer-string))))
          (error (setq msg "zaxis printed something that isn't JSON")))
      (let ((text (string-trim (with-current-buffer err (buffer-string)))))
        (setq msg (if (string-empty-p text) (format "zaxis exited with code %d" status) text))))
    (let ((ep (get-buffer-process err)))
      (when ep (delete-process ep)))
    (kill-buffer out)
    (kill-buffer err)
    (funcall callback result msg)))

;;; Text helpers

(defun zaxis--get (item key)
  (let ((v (alist-get key item)))
    (if (stringp v) v "")))

(defun zaxis--code (item)
  "The code to insert or copy: a console session comes without its prompts."
  (let ((paste (zaxis--get item 'paste)))
    (if (string-empty-p paste) (zaxis--get item 'code) paste)))

(defun zaxis--credit-required (item)
  "Whether ITEM's license asks for credit.  An older core doesn't say: yes."
  (let ((cell (assq 'credit_required item)))
    (if cell (and (cdr cell) t) t)))

(defun zaxis--wants-credit (mode item)
  (pcase mode
    ('never nil)
    ('always t)
    (_ (zaxis--credit-required item))))

(defun zaxis--count (n)
  (let ((n (if (numberp n) n 0)))
    (if (>= n 1000)
        (replace-regexp-in-string "\\.0k\\'" "k" (format "%.1fk" (/ n 1000.0)))
      (number-to-string n))))

(defun zaxis--license-label (item)
  (let* ((l (alist-get 'license item))
         (spdx (zaxis--get l 'spdx)))
    (cond ((not (string-empty-p spdx)) spdx)
          ((equal (zaxis--get l 'kind) "none") "no license")
          ((not (string-empty-p (zaxis--get l 'name))) (zaxis--get l 'name))
          (t "unknown"))))

(defun zaxis--kind (item)
  (let ((k (zaxis--get (alist-get 'license item) 'kind)))
    (if (string-empty-p k) "unknown" k)))

(defun zaxis--kind-face (item)
  (or (cdr (assoc (zaxis--kind item) zaxis--kind-faces)) 'zaxis-unknown))

(defun zaxis--votes-label (item)
  (if (equal (zaxis--get item 'source) "github")
      (concat "★" (zaxis--count (alist-get 'votes item)))
    (concat "▲" (zaxis--count (alist-get 'votes item))
            (if (alist-get 'accepted item) "✓" ""))))

(defun zaxis--source-label (item)
  (pcase (zaxis--get item 'source)
    ("stackoverflow" "SO")
    ("github" "GH")
    ("" "?")
    (s s)))

(defun zaxis--title (item)
  (let ((title (zaxis--get item 'title))
        (parts (alist-get 'parts item)))
    (if (and (numberp parts) (> parts 1))
        (format "%s (%d/%d)" title (alist-get 'part item) parts)
      title)))

(defun zaxis--fit (s width)
  "S cut or padded to WIDTH columns."
  (truncate-string-to-width (replace-regexp-in-string "[ \t\n]+" " " s) width nil ?\s "…"))

(defun zaxis--wrap (text width)
  "TEXT wrapped to WIDTH columns, as a list of lines; newlines start paragraphs."
  (let (out)
    (dolist (para (split-string text "\n" t))
      (let ((line ""))
        (dolist (word (split-string para "[ \t]+" t))
          (if (and (not (string-empty-p line))
                   (> (+ (string-width line) 1 (string-width word)) width))
              (progn (push line out) (setq line word))
            (setq line (if (string-empty-p line) word (concat line " " word)))))
        (unless (string-empty-p line) (push line out))))
    (nreverse out)))

(defun zaxis--faced (s face)
  "S shown in FACE.  `font-lock-face', so font-lock leaves it alone."
  (propertize s 'font-lock-face face))

(defun zaxis--fontify (code mode)
  "CODE highlighted as MODE would, without running MODE's hooks.
The hooks are where language servers and linters start, and a preview
mustn't start any."
  (if (not (and mode (fboundp mode)))
      code
    (condition-case nil
        (let ((faced (with-temp-buffer
                       (insert code)
                       (let ((inhibit-message t) (message-log-max nil))
                         (delay-mode-hooks (funcall mode))
                         (font-lock-ensure))
                       (buffer-string)))
              (plain (substring-no-properties code))
              (pos 0))
          (while (< pos (length faced))
            (let ((next (next-single-property-change pos 'face faced (length faced)))
                  (face (get-text-property pos 'face faced)))
              (when face (put-text-property pos next 'font-lock-face face plain))
              (setq pos next)))
          plain)
      (error code))))

;;; The picker

(defvar zaxis-list-mode-map
  (let ((m (make-sparse-keymap)))
    (dolist (k '("n" "j" "<down>" "C-n")) (define-key m (kbd k) #'zaxis-next))
    (dolist (k '("p" "k" "<up>" "C-p")) (define-key m (kbd k) #'zaxis-previous))
    (define-key m (kbd "RET") #'zaxis-insert)
    (define-key m (kbd "y") #'zaxis-copy)
    (define-key m (kbd "w") #'zaxis-copy)
    (define-key m (kbd "o") #'zaxis-open-source)
    (define-key m (kbd "L") #'zaxis-cycle-license)
    (define-key m (kbd "SPC") #'zaxis-scroll-code-up)
    (define-key m (kbd "DEL") #'zaxis-scroll-code-down)
    (define-key m (kbd "S-SPC") #'zaxis-scroll-code-down)
    (define-key m (kbd "q") #'zaxis-quit)
    (define-key m (kbd "<escape>") #'zaxis-quit)
    m)
  "Keys of the Z-Axis result list.")

(define-derived-mode zaxis-list-mode special-mode "Z-Axis"
  "The results of a Z-Axis search.  RET inserts the selected code.
\\{zaxis-list-mode-map}"
  (setq truncate-lines t)
  (setq-local font-lock-defaults '(nil t))
  (font-lock-mode 1)
  (hl-line-mode 1)
  (setq-local mode-line-format
              '(" RET insert  y copy  o open page  L license  SPC/DEL scroll  q close"))
  (add-hook 'post-command-hook #'zaxis--follow nil t)
  (add-hook 'kill-buffer-hook #'zaxis--on-kill nil t))

(define-derived-mode zaxis-preview-mode special-mode "Z-Axis code"
  "The code of the selected Z-Axis result, and where it came from."
  (setq truncate-lines t)
  (setq-local font-lock-defaults '(nil t))
  (font-lock-mode 1)
  (setq-local mode-line-format nil))

(defun zaxis--current (&optional session)
  (let ((S (or session zaxis--this zaxis--last)))
    (when (and S (not (zaxis--session-loading S)) (zaxis--session-items S)
               (buffer-live-p (zaxis--session-list-buf S)))
      (with-current-buffer (zaxis--session-list-buf S)
        (nth (1- (line-number-at-pos)) (zaxis--session-items S))))))

(defun zaxis--render-list (S)
  (with-current-buffer (zaxis--session-list-buf S)
    (let ((inhibit-read-only t)
          (width (max 40 (if (window-live-p (zaxis--session-list-win S))
                             (window-body-width (zaxis--session-list-win S))
                           80)))
          (items (zaxis--session-items S)))
      (erase-buffer)
      (cond
       ((zaxis--session-loading S)
        (insert "\n  " (zaxis--faced "Searching the web…" 'shadow) "\n"))
       ((null items)
        (insert "\n  No snippets found.\n")
        (dolist (e (zaxis--session-errors S))
          (insert "  " (zaxis--faced (format "%s: %s" (zaxis--get e 'source) (zaxis--get e 'error)) 'error) "\n"))
        (insert "\n  " (format "L   try another license filter (now: %s)" (zaxis--session-license S))
                "\n  q   close\n"))
       (t
        (let ((first t))
          (dolist (item items)
            (unless first (insert "\n"))
            (setq first nil)
            (let* ((lic (zaxis--fit (zaxis--license-label item) 12))
                   (votes (zaxis--fit (zaxis--votes-label item) 7))
                   (src (zaxis--source-label item))
                   (title (zaxis--fit (zaxis--title item) (max 8 (- width 12 7 (string-width src) 4)))))
              (insert (zaxis--faced lic (zaxis--kind-face item)) " "
                      (zaxis--faced votes 'font-lock-constant-face) " "
                      (zaxis--faced src 'shadow) " " (string-trim-right title)))))))
      (setq header-line-format
            (format " %s · %s · license: %s"
                    (zaxis--heading S)
                    (cond ((zaxis--session-loading S) "searching")
                          (t (format "%d results" (length items))))
                    (zaxis--session-license S)))
      (goto-char (point-min))
      (when (window-live-p (zaxis--session-list-win S))
        (set-window-point (zaxis--session-list-win S) (point-min)))))
  (setf (zaxis--session-shown S) 'none)
  (zaxis--render-preview S))

(defun zaxis--heading (S)
  "The question, or in `zaxis-stuck' what the local model made of it."
  (let* ((report (zaxis--session-report S))
         (summary (and report (zaxis--get report 'summary))))
    ;; `face', not `font-lock-face': this goes in the header line.
    (cond ((not (zaxis--session-stuck S)) (zaxis--session-query S))
          ((zaxis--session-loading S)
           (propertize "✦ local model: reading your code" 'face 'zaxis-model))
          ((and summary (not (string-empty-p summary)))
           (concat (propertize "✦ local model: " 'face 'zaxis-model) summary))
          (t (zaxis--session-query S)))))

(defun zaxis--note (S item)
  "The local model's note on why ITEM fits, or nil."
  (let* ((notes (alist-get 'notes (zaxis--session-report S)))
         (id (zaxis--get item 'id))
         (note (and (zaxis--session-stuck S) (listp notes) (not (string-empty-p id))
                    (alist-get (intern id) notes))))
    (and (stringp note) (not (string-empty-p note)) note)))

(defun zaxis--render-preview (S)
  (let ((item (zaxis--current S))
        (buf (zaxis--session-prev-buf S)))
    (when (buffer-live-p buf)
      (setf (zaxis--session-shown S) item)
      (with-current-buffer buf
        (let ((inhibit-read-only t)
              (width (max 20 (- (if (window-live-p (zaxis--session-prev-win S))
                                    (window-body-width (zaxis--session-prev-win S))
                                  80)
                                3))))
          (erase-buffer)
          (if (not item)
              (progn
                (setq header-line-format " preview")
                (insert (zaxis--faced (if (zaxis--session-loading S) "Searching…" "") 'shadow)))
            (setq header-line-format
                  (list " " (zaxis--faced (zaxis--license-label item) (zaxis--kind-face item))
                        " " (zaxis--kind item)))
            (let ((src (zaxis--get item 'url))
                  (author (zaxis--get item 'author)))
              (unless (string-empty-p author) (setq src (concat src "  by " author)))
              (unless (equal (zaxis--code item) (zaxis--get item 'code))
                (setq src (concat src "  · console session: prompts left out")))
              (insert (zaxis--faced src 'shadow) "\n\n"))
            ;; The local model's note: its words, never the code's.
            (let ((note (zaxis--note S item)))
              (when note
                (dolist (l (zaxis--wrap (concat "✦ local model: " note) width))
                  (insert (zaxis--faced l 'zaxis-model) "\n"))
                (insert "\n")))
            (let ((before (zaxis--get item 'text_before))
                  (after (zaxis--get item 'text_after)))
              (unless (string-empty-p before)
                (dolist (l (zaxis--wrap before width))
                  (insert (zaxis--faced (concat "│ " l) 'zaxis-prose) "\n"))
                (insert "\n"))
              (insert (zaxis--fontify (zaxis--code item) (zaxis--session-lang-mode S)) "\n")
              (unless (string-empty-p after)
                (insert "\n")
                (dolist (l (zaxis--wrap after width))
                  (insert (zaxis--faced (concat "│ " l) 'zaxis-prose) "\n")))))
          (goto-char (point-min))
          (when (window-live-p (zaxis--session-prev-win S))
            (set-window-point (zaxis--session-prev-win S) (point-min))
            (set-window-start (zaxis--session-prev-win S) (point-min))))))))

(defun zaxis--session-lang-mode (S)
  (let ((target (zaxis--session-target S)))
    (and (buffer-live-p target) (buffer-local-value 'major-mode target))))

(defun zaxis--follow ()
  "Show the code of the result point is on."
  (let ((S zaxis--this))
    (when (and S (not (eq (zaxis--current S) (zaxis--session-shown S))))
      (zaxis--render-preview S))))

(defun zaxis--load (S)
  "Search again, for the session's current license filter."
  (let ((old (zaxis--session-process S)))
    (when (process-live-p old) (delete-process old)))
  (let ((token (cl-incf (zaxis--session-token S))))
    (setf (zaxis--session-loading S) t
          (zaxis--session-items S) nil
          (zaxis--session-errors S) nil
          (zaxis--session-report S) nil)
    (zaxis--render-list S)
    (setf (zaxis--session-process S)
          (funcall (zaxis--session-fetch S) (zaxis--session-license S)
                   (lambda (result err) (zaxis--on-result S token result err))))))

(defun zaxis--on-result (S token result err)
  ;; A result for an older filter, or for a closed picker, is dropped.
  (when (and (= token (zaxis--session-token S)) (not (zaxis--session-closed S))
             (buffer-live-p (zaxis--session-list-buf S)))
    (setf (zaxis--session-loading S) nil
          (zaxis--session-process S) nil
          (zaxis--session-items S) (and result (alist-get 'snippets result))
          (zaxis--session-report S) (and result (alist-get 'stuck result))
          (zaxis--session-errors S)
          (if err
              (list (list (cons 'source "zaxis") (cons 'error err)))
            (alist-get 'errors result)))
    (when err (message "zaxis: %s" err))
    (let ((fallback (zaxis--get (zaxis--session-report S) 'fallback)))
      (unless (or err (string-empty-p fallback)) (message "zaxis: %s" fallback)))
    (zaxis--render-list S)))

(defun zaxis--open (opts)
  "Open the picker.  OPTS is a plist: :query :lang :license :credit
:target (the buffer to insert into) :point, :stuck (non-nil for
`zaxis-stuck') and :fetch, a function of a license and a callback that
runs the search."
  (when (and zaxis--last (not (zaxis--session-closed zaxis--last)))
    (zaxis--close zaxis--last))
  (let* ((target (plist-get opts :target))
         (S (zaxis--make-session
             :query (plist-get opts :query)
             :lang (plist-get opts :lang)
             :license (or (plist-get opts :license) zaxis-license)
             :credit (or (plist-get opts :credit) zaxis-credit)
             :stuck (plist-get opts :stuck)
             :target target
             :marker (with-current-buffer target
                       (copy-marker (or (plist-get opts :point) (point))))
             :fetch (plist-get opts :fetch)
             :list-buf (generate-new-buffer "*zaxis*")
             :prev-buf (generate-new-buffer "*zaxis code*"))))
    (with-current-buffer (zaxis--session-list-buf S)
      (zaxis-list-mode)
      (setq zaxis--this S))
    (with-current-buffer (zaxis--session-prev-buf S)
      (zaxis-preview-mode)
      (setq zaxis--this S))
    (setq zaxis--last S)
    (zaxis--show S)
    (zaxis--load S)
    S))

(defun zaxis--show (S)
  "Show the list and the code side by side at the bottom of the frame."
  (let ((list-win (display-buffer (zaxis--session-list-buf S)
                                  '((display-buffer-in-side-window)
                                    (side . bottom) (slot . -1) (window-height . 0.4)
                                    (window-parameters (no-delete-other-windows . t)))))
        (prev-win (display-buffer (zaxis--session-prev-buf S)
                                  '((display-buffer-in-side-window)
                                    (side . bottom) (slot . 1)
                                    (window-parameters (no-delete-other-windows . t))))))
    (setf (zaxis--session-list-win S) list-win
          (zaxis--session-prev-win S) prev-win)
    (when (window-live-p list-win) (select-window list-win))))

(defun zaxis--close (S)
  (unless (zaxis--session-closed S)
    (setf (zaxis--session-closed S) t)
    (let ((p (zaxis--session-process S)))
      (when (process-live-p p) (delete-process p)))
    (dolist (w (list (zaxis--session-prev-win S) (zaxis--session-list-win S)))
      (when (window-live-p w) (ignore-errors (delete-window w))))
    (dolist (b (list (zaxis--session-prev-buf S) (zaxis--session-list-buf S)))
      (when (buffer-live-p b) (kill-buffer b)))
    (let ((w (and (buffer-live-p (zaxis--session-target S))
                  (get-buffer-window (zaxis--session-target S)))))
      (when w (select-window w)))))

(defun zaxis--on-kill ()
  (when (and zaxis--this (not (zaxis--session-closed zaxis--this)))
    (zaxis--close zaxis--this)))

(defun zaxis--session-here ()
  (or zaxis--this zaxis--last (user-error "zaxis: no picker is open")))

;;; Commands

(defun zaxis-next (&optional n)
  "Select the next result (or the Nth next)."
  (interactive "p")
  (let ((S (zaxis--session-here)))
    (with-current-buffer (zaxis--session-list-buf S)
      (let ((count (length (zaxis--session-items S))))
        (when (> count 0)
          (let ((line (max 1 (min count (+ (line-number-at-pos) (or n 1))))))
            (goto-char (point-min))
            (forward-line (1- line))
            (when (window-live-p (zaxis--session-list-win S))
              (set-window-point (zaxis--session-list-win S) (point)))))))
    (zaxis--follow-session S)))

(defun zaxis-previous (&optional n)
  "Select the previous result (or the Nth previous)."
  (interactive "p")
  (zaxis-next (- (or n 1))))

(defun zaxis--follow-session (S)
  (unless (eq (zaxis--current S) (zaxis--session-shown S))
    (zaxis--render-preview S)))

(defun zaxis--insert-into (buffer marker item credit-mode)
  "Insert ITEM's code into BUFFER below the line at MARKER, at its indentation.
A blank line is replaced instead.  A credit comment goes first when
CREDIT-MODE and the license say so."
  (with-current-buffer buffer
    (when buffer-read-only (user-error "zaxis: %s is read-only" (buffer-name)))
    (goto-char marker)
    (let* ((cur (buffer-substring-no-properties (line-beginning-position) (line-end-position)))
           (indent (if (string-match "\\`[ \t]*" cur) (match-string 0 cur) ""))
           (blank (string-match-p "\\`[ \t]*\\'" cur))
           (credit (and (zaxis--wants-credit credit-mode item)
                        (let ((a (zaxis--get item 'attribution)))
                          (if (string-empty-p a) (zaxis--get item 'url) a))))
           (can-comment (and (stringp comment-start)
                             (not (string-empty-p (string-trim comment-start)))))
           (lines (mapcar (lambda (l) (if (string-empty-p l) "" (concat indent l)))
                          (split-string (zaxis--code item) "\n")))
           start)
      (if blank
          (delete-region (line-beginning-position) (line-end-position))
        (end-of-line)
        (insert "\n"))
      (setq start (point))
      (when (and credit can-comment)
        (insert indent credit)
        (comment-region start (line-end-position))
        (end-of-line)
        (insert "\n"))
      (insert (mapconcat #'identity lines "\n"))
      (beginning-of-line)
      (let ((from (concat "zaxis: inserted code from " (zaxis--get item 'url))))
        (cond ((and credit can-comment) (message "%s with a credit comment" from))
              (credit (message "zaxis: no comment syntax in this buffer, so no credit line was added"))
              ((and (not (eq credit-mode 'never)) (not (zaxis--credit-required item)))
               (message "%s (%s, free to use: no credit needed)" from (zaxis--license-label item)))
              (t (message "%s" from)))))))

(defun zaxis-insert ()
  "Insert the selected code below point in the buffer you searched from."
  (interactive)
  (let* ((S (zaxis--session-here))
         (item (zaxis--current S)))
    (when item
      (let ((target (zaxis--session-target S)))
        (zaxis--close S)
        (if (not (buffer-live-p target))
            (message "zaxis: the buffer you searched from is gone, so nothing was inserted")
          (let ((w (get-buffer-window target)))
            (if w
                (with-selected-window w
                  (zaxis--insert-into target (zaxis--session-marker S) item (zaxis--session-credit S)))
              (zaxis--insert-into target (zaxis--session-marker S) item (zaxis--session-credit S)))))))))

(defun zaxis-copy ()
  "Copy the selected code to the kill ring."
  (interactive)
  (let ((item (zaxis--current (zaxis--session-here))))
    (when item
      (kill-new (zaxis--code item))
      (if (zaxis--credit-required item)
          (message "zaxis: copied. Credit it: %s"
                   (let ((a (zaxis--get item 'attribution))) (if (string-empty-p a) (zaxis--get item 'url) a)))
        (message "zaxis: copied (%s, free to use)" (zaxis--license-label item))))))

(defun zaxis-open-source ()
  "Open the page the selected code came from."
  (interactive)
  (let* ((item (zaxis--current (zaxis--session-here)))
         (url (and item (zaxis--get item 'url))))
    ;; Only web pages: a result never needs a file or program link opened.
    (when (and url (string-match-p "\\`https?://" url))
      (browse-url url))))

(defun zaxis-cycle-license ()
  "Switch the licenses shown: any, permissive, known."
  (interactive)
  (let* ((S (zaxis--session-here))
         (next (or (cadr (member (zaxis--session-license S) zaxis--license-cycle))
                   (car zaxis--license-cycle))))
    (setf (zaxis--session-license S) next)
    (zaxis--load S)))

(defun zaxis--scroll (S up)
  (let ((w (zaxis--session-prev-win S)))
    (when (window-live-p w)
      (with-selected-window w
        (ignore-errors (if up (scroll-up-command) (scroll-down-command)))))))

(defun zaxis-scroll-code-up ()
  "Scroll the code forward."
  (interactive)
  (zaxis--scroll (zaxis--session-here) t))

(defun zaxis-scroll-code-down ()
  "Scroll the code back."
  (interactive)
  (zaxis--scroll (zaxis--session-here) nil))

(defun zaxis-quit ()
  "Close the picker without inserting anything."
  (interactive)
  (zaxis--close (zaxis--session-here)))

(defun zaxis--lang ()
  "The current buffer's language, as its major mode names it.
zaxis knows mode names (`python-ts-mode', `c++-mode', `emacs-lisp-mode')."
  (unless (or (eq major-mode 'fundamental-mode) (derived-mode-p 'text-mode))
    (symbol-name major-mode)))

;;;###autoload
(defun zaxis (query)
  "Find code people published on the web for QUERY, and pick one to insert.
With a one-line region, the region is the question."
  (interactive
   (list (let ((region (and (use-region-p)
                            (string-trim (buffer-substring-no-properties (region-beginning) (region-end))))))
           (if (and region (not (string-empty-p region)) (not (string-match-p "\n" region)))
               region
             (read-string "Find code: ")))))
  (zaxis--start query nil))

(defun zaxis--start (query stuck)
  "Search for QUERY from the current buffer; with STUCK, as `zaxis-stuck'."
  (when (string-empty-p (string-trim query))
    (user-error "zaxis: ask a question, such as \"reverse a list\""))
  ;; Asked from inside the picker: the new search is for the same file.
  (when (and zaxis--this (buffer-live-p (zaxis--session-target zaxis--this)))
    (let ((marker (zaxis--session-marker zaxis--this)))
      (set-buffer (zaxis--session-target zaxis--this))
      (goto-char marker)))
  ;; `zaxis-stuck' is asked to read the code, so it does even with
  ;; `zaxis-context' off.
  (let* ((read (or zaxis-context stuck))
         (lang (zaxis--lang))
         (code (when read
                 (buffer-substring-no-properties (point-min) (min (point-max) (+ (point-min) 2000000)))))
         (cursor (when read (line-number-at-pos))))
    (zaxis--open
     (list :query query :lang lang :target (current-buffer) :point (point) :stuck stuck
           :fetch (lambda (license callback)
                    (zaxis--fetch (zaxis--args query lang license cursor stuck) code callback))))))

;;;###autoload
(defun zaxis-stuck (query)
  "I'm stuck here: find published code that fits the code around point.
A model running on your own computer reads that code and QUERY (the
step you're stuck on), suggests searches, and puts the snippets that fit
first, with a short note on why.  It never writes or changes code.  Off
until you set `zaxis-local-model'."
  (interactive
   (progn
     (unless zaxis-local-model
       (user-error "zaxis: `zaxis-stuck' uses a model running on your own computer (Ollama, LM Studio or llama-server). Turn it on with (setq zaxis-local-model t)"))
     (zaxis--warm)
     (list (read-string "Stuck on which step? "))))
  (unless zaxis-local-model
    (user-error "zaxis: set `zaxis-local-model' to use `zaxis-stuck'"))
  (zaxis--start query t))

(provide 'zaxis)
;;; zaxis.el ends here
