;;; zaxis-test.el --- Tests for zaxis.el  -*- coding: utf-8; lexical-binding: t; -*-

;; Run: emacs --batch -Q -L editors/emacs -l editors/emacs/test/zaxis-test.el -f ert-run-tests-batch-and-exit
;; Drives the picker with canned results; needs no network or zaxis program.

;;; Code:

(require 'ert)
(require 'zaxis)
(require 'python)

(defconst zaxis-test--fixture
  '((query . "reverse a list")
    (snippets
     ((id . "so:1:1") (source . "stackoverflow") (title . "How do I reverse a list?")
      (code . ">>> xs[::-1]\n[3, 2, 1]") (paste . "xs[::-1]\n# [3, 2, 1]")
      (text_before . "Use a slice with a negative step. It's the shortest way:")
      (text_after . "It makes a new list.")
      (url . "https://stackoverflow.com/a/1") (author . "ann")
      (license (spdx . "CC-BY-SA-4.0") (name . "CC BY-SA 4.0") (kind . "share-alike"))
      (votes . 1739) (accepted . t)
      (attribution . "Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)")
      (credit_required . t))
     ((id . "gh:1") (source . "github") (title . "alice/tools: rev.py")
      (code . "def rev(xs):\n    return list(reversed(xs))")
      (url . "https://github.com/alice/tools/blob/main/rev.py") (author . "alice")
      (license (spdx . "MIT") (name . "MIT License") (kind . "permissive"))
      (votes . 42)
      (attribution . "Source: https://github.com/alice/tools/blob/main/rev.py by alice (license: MIT)")
      (credit_required)))))

(defvar zaxis-test--fetched nil "Licenses the picker asked for, newest first.")
(defvar zaxis-test--callbacks nil "Callbacks of searches not answered yet.")

(defmacro zaxis-test--with-buffer (content &rest body)
  "Run BODY in a python-mode buffer holding CONTENT, shown in the selected window."
  (declare (indent 1))
  `(let ((buf (generate-new-buffer "zaxis-test.py")))
     (unwind-protect
         (progn
           (switch-to-buffer buf)
           (python-mode)
           (insert ,content)
           ,@body)
       (when (and zaxis--last (not (zaxis--session-closed zaxis--last)))
         (zaxis--close zaxis--last))
       (kill-buffer buf))))

(defun zaxis-test--open (&optional result credit)
  "Open the picker at point; the search answers RESULT at once.
With RESULT `wait', the answer waits in `zaxis-test--callbacks'."
  (setq zaxis-test--fetched nil zaxis-test--callbacks nil)
  (zaxis--open (list :query "reverse a list" :lang "python" :target (current-buffer)
                     :credit credit
                     :fetch (lambda (license cb)
                              (push license zaxis-test--fetched)
                              (if (eq result 'wait)
                                  (push cb zaxis-test--callbacks)
                                (funcall cb (or result zaxis-test--fixture) nil))
                              nil))))

(defun zaxis-test--text (buffer)
  (with-current-buffer buffer (buffer-substring-no-properties (point-min) (point-max))))

(defun zaxis-test--lines (buffer)
  (split-string (zaxis-test--text buffer) "\n"))

(ert-deftest zaxis-test-rows-and-preview ()
  (zaxis-test--with-buffer "def f(xs):\n    "
    (let* ((S (zaxis-test--open))
           (rows (zaxis-test--lines (zaxis--session-list-buf S)))
           (code (zaxis-test--text (zaxis--session-prev-buf S))))
      (should (equal zaxis-test--fetched '("any")))
      (should (= (length rows) 2))
      (should (string-match-p "CC-BY-SA-4.0 +▲1.7k✓ +SO How do I" (nth 0 rows)))
      (should (string-match-p "MIT +★42 +GH alice/tools" (nth 1 rows)))
      (should (eq (get-text-property 0 'font-lock-face (with-current-buffer (zaxis--session-list-buf S) (buffer-string)))
                  'zaxis-share))
      (should (string-match-p "2 results · license: any"
                              (with-current-buffer (zaxis--session-list-buf S) header-line-format)))
      ;; The preview: where it's from, the author's words, the code without prompts.
      (should (string-match-p "\\`https://stackoverflow.com/a/1  by ann  · console session: prompts left out" code))
      (should (string-match-p "│ Use a slice with a negative step" code))
      (should (string-match-p "^xs\\[::-1\\]\n# \\[3, 2, 1\\]" code))
      (should (string-match-p "│ It makes a new list\\." code))
      (should-not (string-match-p ">>>" code))
      (should (< (string-match "│ Use a slice" code) (string-match "xs\\[::-1\\]" code) (string-match "│ It makes" code)))
      ;; Prose is shown as prose, and the code keeps python-mode's colors.
      (with-current-buffer (zaxis--session-prev-buf S)
        (goto-char (point-min))
        (search-forward "│ Use")
        (should (eq (get-text-property (match-beginning 0) 'font-lock-face) 'zaxis-prose))
        (search-forward "# [3, 2, 1]")
        (should (seq-intersection '(font-lock-comment-face font-lock-comment-delimiter-face)
                                  (ensure-list (get-text-property (match-beginning 0) 'font-lock-face))))))))

(ert-deftest zaxis-test-moving-follows ()
  (zaxis-test--with-buffer ""
    (let ((S (zaxis-test--open)))
      (with-current-buffer (zaxis--session-list-buf S)
        (zaxis-next)
        (should (string-match-p "rev.py  by alice" (zaxis-test--text (zaxis--session-prev-buf S))))
        (should (equal (zaxis--get (zaxis--current S) 'id) "gh:1"))
        (zaxis-next)
        (should (equal (zaxis--get (zaxis--current S) 'id) "gh:1"))
        (zaxis-previous)
        (should (equal (zaxis--get (zaxis--current S) 'id) "so:1:1"))
        (should (string-match-p "stackoverflow.com/a/1" (zaxis-test--text (zaxis--session-prev-buf S))))))))

(ert-deftest zaxis-test-insert-on-a-blank-line-with-credit ()
  (zaxis-test--with-buffer "def f(xs):\n    "
    (zaxis-test--open)
    (zaxis-insert)
    (should (equal (zaxis-test--lines (current-buffer))
                   '("def f(xs):"
                     "    # Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)"
                     "    xs[::-1]"
                     "    # [3, 2, 1]")))
    (should (= (line-number-at-pos) 4))
    (should (zaxis--session-closed zaxis--last))
    (should-not (buffer-live-p (zaxis--session-list-buf zaxis--last)))))

(ert-deftest zaxis-test-insert-below-a-line ()
  (zaxis-test--with-buffer "def f(xs):\n    ys = xs\nend"
    (goto-char (point-min))
    (forward-line 1)
    (let ((S (zaxis-test--open)))
      (with-current-buffer (zaxis--session-list-buf S) (zaxis-next))
      (zaxis-insert))
    (should (equal (zaxis-test--lines (current-buffer))
                   '("def f(xs):" "    ys = xs" "    def rev(xs):" "        return list(reversed(xs))" "end")))))

(ert-deftest zaxis-test-credit-settings ()
  ;; MIT under auto: no comment.  always: a comment.  never: none.
  (dolist (case '((auto "def rev(xs):") (always "# Source: https://github.com/alice/tools/blob/main/rev.py by alice (license: MIT)") (never "def rev(xs):")))
    (zaxis-test--with-buffer ""
      (let ((S (zaxis-test--open nil (car case))))
        (with-current-buffer (zaxis--session-list-buf S) (zaxis-next))
        (zaxis-insert)
        (should (equal (car (zaxis-test--lines (current-buffer))) (cadr case))))))
  ;; CC BY-SA under never: no comment.
  (zaxis-test--with-buffer ""
    (zaxis-test--open nil 'never)
    (zaxis-insert)
    (should (equal (zaxis-test--lines (current-buffer)) '("xs[::-1]" "# [3, 2, 1]")))))

(ert-deftest zaxis-test-credit-uses-the-buffers-comment-syntax ()
  (let ((buf (generate-new-buffer "zaxis-test.el")))
    (unwind-protect
        (with-current-buffer buf
          (switch-to-buffer buf)
          (emacs-lisp-mode)
          (zaxis-test--open)
          (zaxis-insert)
          (should (equal (car (zaxis-test--lines buf))
                         ";; Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)")))
      (kill-buffer buf)))
  (let ((buf (generate-new-buffer "zaxis-test.txt")))
    (unwind-protect
        (with-current-buffer buf
          (switch-to-buffer buf)
          (fundamental-mode)
          (setq-local comment-start nil)
          (zaxis-test--open)
          (zaxis-insert)
          (should (equal (zaxis-test--lines buf) '("xs[::-1]" "# [3, 2, 1]"))))
      (kill-buffer buf))))

(ert-deftest zaxis-test-never-inserts-prose-or-prompts ()
  (zaxis-test--with-buffer ""
    (zaxis-test--open nil 'always)
    (zaxis-insert)
    (let ((text (zaxis-test--text (current-buffer))))
      (should-not (string-match-p "negative step\\|new list\\|>>>" text)))))

(ert-deftest zaxis-test-copy ()
  (zaxis-test--with-buffer ""
    (zaxis-test--open)
    (zaxis-copy)
    (should (equal (current-kill 0) "xs[::-1]\n# [3, 2, 1]"))
    (should-not (zaxis--session-closed zaxis--last))))

(ert-deftest zaxis-test-open-source-only-opens-web-pages ()
  (zaxis-test--with-buffer ""
    (let (opened)
      (cl-letf (((symbol-function 'browse-url) (lambda (url &rest _) (push url opened))))
        (zaxis-test--open)
        (zaxis-open-source)
        (set-buffer buf)
        (zaxis-test--open (list (cons 'snippets (list (list (cons 'code "x") (cons 'url "file:///etc/passwd"))))))
        (zaxis-open-source))
      (should (equal opened '("https://stackoverflow.com/a/1"))))))

(ert-deftest zaxis-test-license-cycle-searches-again ()
  (zaxis-test--with-buffer ""
    (let ((S (zaxis-test--open)))
      (zaxis-cycle-license)
      (should (equal (zaxis--session-license S) "permissive"))
      (zaxis-cycle-license)
      (zaxis-cycle-license)
      (should (equal zaxis-test--fetched '("any" "known" "permissive" "any")))
      (should (string-match-p "license: any" (with-current-buffer (zaxis--session-list-buf S) header-line-format))))))

(ert-deftest zaxis-test-loading-and-stale-results ()
  (zaxis-test--with-buffer ""
    (let ((S (zaxis-test--open 'wait)))
      (should (string-match-p "Searching the web" (zaxis-test--text (zaxis--session-list-buf S))))
      (should-not (zaxis--current S))
      (zaxis-cycle-license)
      ;; The answer to the first search comes last, and must be ignored.
      (funcall (car zaxis-test--callbacks) zaxis-test--fixture nil)
      (should (= (length (zaxis-test--lines (zaxis--session-list-buf S))) 2))
      (funcall (cadr zaxis-test--callbacks) '((snippets)) nil)
      (should (= (length (zaxis-test--lines (zaxis--session-list-buf S))) 2))
      (zaxis-quit)
      (funcall (car zaxis-test--callbacks) zaxis-test--fixture nil)
      (should-not (buffer-live-p (zaxis--session-list-buf S))))))

(ert-deftest zaxis-test-empty-results-and-errors ()
  (zaxis-test--with-buffer ""
    (let ((S (zaxis-test--open '((snippets) (errors ((source . "web") (error . "rate limited")))))))
      (should (string-match-p "No snippets found" (zaxis-test--text (zaxis--session-list-buf S))))
      (should (string-match-p "web: rate limited" (zaxis-test--text (zaxis--session-list-buf S))))
      (zaxis-insert)
      (should (equal (zaxis-test--text buf) ""))
      (should-not (zaxis--session-closed S)))))

(ert-deftest zaxis-test-quit-cleans-up ()
  (zaxis-test--with-buffer ""
    (let* ((S (zaxis-test--open))
           (bufs (list (zaxis--session-list-buf S) (zaxis--session-prev-buf S))))
      (zaxis-quit)
      (should-not (seq-some #'buffer-live-p bufs))
      (should (eq (window-buffer (selected-window)) (zaxis--session-target S)))
      (should (equal (zaxis-test--text (current-buffer)) "")))))

(ert-deftest zaxis-test-args ()
  (let ((zaxis-limit 5) (zaxis-web "duckduckgo"))
    (should (equal (zaxis--args "reverse a list" "python-ts-mode" "permissive" 12)
                   '("search" "--json" "--limit" "5" "--license" "permissive" "--lang" "python-ts-mode"
                     "--engine" "duckduckgo" "--context" "-" "--cursor" "12" "--" "reverse a list"))))
  (let ((zaxis-limit 30) (zaxis-web t))
    (should (equal (zaxis--args "x" nil "any")
                   '("search" "--json" "--limit" "30" "--license" "any" "--web" "--" "x")))))

(ert-deftest zaxis-test-lang ()
  (with-temp-buffer
    (python-mode)
    (should (equal (zaxis--lang) "python-mode"))
    (text-mode)
    (should-not (zaxis--lang))))

;; zaxis itself runs as a process.  These use sh (Git for Windows has one)
;; as a stand-in that reads stdin and prints like zaxis.

(defun zaxis-test--run (script code)
  "Run SCRIPT with sh the way `zaxis--fetch' runs zaxis; return (RESULT ERR)."
  (let ((zaxis-command (list "sh" "-c" script "zaxis"))
        done)
    (zaxis--fetch '("search") code (lambda (result err) (setq done (list result err))))
    (let ((end (+ (float-time) 10)))
      (while (and (not done) (< (float-time) end))
        (accept-process-output nil 0.05)))
    done))

(ert-deftest zaxis-test-fetch-runs-a-process ()
  (skip-unless (executable-find "sh"))
  ;; The buffer goes in as UTF-8 and comes back out of the JSON intact.
  (let ((r (zaxis-test--run "printf '{\"query\":\"'; cat; printf '%s' '\",\"snippets\":[{\"title\":\"\\u00e9\"}]}'" "héllo ▲")))
    (should (equal (alist-get 'query (car r)) "héllo ▲"))
    (should (equal (alist-get 'title (car (alist-get 'snippets (car r)))) "é"))
    (should-not (cadr r)))
  (let ((r (zaxis-test--run "echo 'zaxis: bad flag' >&2; exit 2" nil)))
    (should-not (car r))
    (should (equal (cadr r) "zaxis: bad flag")))
  (let ((r (zaxis-test--run "echo not json" nil)))
    (should (equal (cadr r) "zaxis printed something that isn't JSON"))))

(ert-deftest zaxis-test-missing-program ()
  (let ((zaxis-command "zaxis-no-such-program") got)
    (zaxis--fetch '("search") nil (lambda (result err) (setq got (list result err))))
    (should-not (car got))
    (should (string-match-p "couldn't run zaxis-no-such-program.*zaxis-command" (cadr got)))))

(defconst zaxis-test--note "print('model') keeps your recursion")

(defun zaxis-test--stuck-result ()
  "The fixture with what `zaxis --stuck' adds: the local model's report."
  (append zaxis-test--fixture
          `((stuck (model . "gemma3:4b")
                   (summary . "recursive fib(n) without a cache; asks how to make it fast")
                   (notes (so:1:1 . ,zaxis-test--note))))))

(ert-deftest zaxis-test-stuck-shows-the-models-words-apart-from-the-code ()
  (zaxis-test--with-buffer ""
    (let* ((result (zaxis-test--stuck-result))
           (S (zaxis--open (list :query "make fib fast" :lang "python" :target (current-buffer) :stuck t
                                 :fetch (lambda (_license cb) (funcall cb result nil) nil))))
           (header (with-current-buffer (zaxis--session-list-buf S) header-line-format))
           (code (zaxis-test--text (zaxis--session-prev-buf S))))
      (should (string-match-p "✦ local model: recursive fib(n) without a cache" header))
      (should (string-match-p (regexp-quote (concat "✦ local model: " zaxis-test--note)) code))
      (with-current-buffer (zaxis--session-prev-buf S)
        (goto-char (point-min))
        (search-forward "✦ local model")
        (should (eq (get-text-property (match-beginning 0) 'font-lock-face) 'zaxis-model)))
      (zaxis-insert)
      (should (equal (zaxis-test--lines (current-buffer))
                     '("# Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)"
                       "xs[::-1]" "# [3, 2, 1]"))))))

(ert-deftest zaxis-test-plain-search-has-no-model-heading ()
  (zaxis-test--with-buffer ""
    (let* ((result (zaxis-test--stuck-result))
           (S (zaxis--open (list :query "reverse a list" :lang "python" :target (current-buffer)
                                 :fetch (lambda (_license cb) (funcall cb result nil) nil)))))
      (should (string-match-p "\\` reverse a list · 2 results"
                              (with-current-buffer (zaxis--session-list-buf S) header-line-format)))
      (should-not (string-match-p "local model" (zaxis-test--text (zaxis--session-prev-buf S)))))))

(ert-deftest zaxis-test-stuck-args-and-opt-in ()
  (let ((zaxis-limit 30) (zaxis-web nil)
        (zaxis-local-model "m") (zaxis-local-model-url "http://localhost:1234/v1") (zaxis-local-model-timeout 9))
    (should (equal (zaxis--args "make fib fast" "python" "any" 3 t)
                   '("search" "--json" "--limit" "30" "--license" "any" "--lang" "python"
                     "--context" "-" "--cursor" "3"
                     "--stuck" "--model-url" "http://localhost:1234/v1" "--model" "m" "--model-timeout" "9s"
                     "--" "make fib fast")))
    (should-not (member "--stuck" (zaxis--args "q" "python" "any" 3))))
  (let ((zaxis-local-model nil))
    (should-error (zaxis-stuck "make fib fast") :type 'user-error)))

(provide 'zaxis-test)
;;; zaxis-test.el ends here
