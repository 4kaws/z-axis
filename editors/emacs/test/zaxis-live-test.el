;;; zaxis-live-test.el --- zaxis.el against the real zaxis  -*- coding: utf-8; lexical-binding: t; -*-

;; Run: ZAXIS_BIN=/path/to/zaxis emacs --batch -Q -L editors/emacs -l editors/emacs/test/zaxis-live-test.el
;; Uses the network (and Stack Overflow's daily quota), so run it now and then.

;;; Code:

(require 'zaxis)
(require 'python)

(defvar zaxis-live--failures 0)

(defun zaxis-live--check (ok msg)
  (princ (format "%s %s\n" (if ok "ok   " "FAIL ") msg))
  (unless ok (setq zaxis-live--failures (1+ zaxis-live--failures))))

(let* ((root (expand-file-name "../../.." (file-name-directory (or load-file-name buffer-file-name))))
       (bin (or (getenv "ZAXIS_BIN")
                (seq-find #'file-exists-p (list (expand-file-name "bin/zaxis.exe" root)
                                                (expand-file-name "bin/zaxis" root)))
                "zaxis"))
       (zaxis-command bin)
       (buf (generate-new-buffer "live.py")))
  (princ (format "using %s\n" bin))
  (switch-to-buffer buf)
  (python-mode)
  (insert "import os\n\ndef newest_first(xs):\n    \n")
  (goto-char (point-min))
  (forward-line 3)
  (end-of-line)
  (let* ((start (float-time))
         (S (zaxis "reverse a list")))
    (while (and (zaxis--session-loading S) (< (- (float-time) start) 60))
      (accept-process-output nil 0.1))
    (let ((items (zaxis--session-items S)))
      (zaxis-live--check (not (zaxis--session-loading S)) (format "zaxis answered in %.1fs" (- (float-time) start)))
      (zaxis-live--check (> (length items) 0) (format "%d snippets %s" (length items) (or (zaxis--session-errors S) "")))
      (zaxis-live--check (= (length items) (count-lines 1 (1+ (buffer-size (zaxis--session-list-buf S)))))
                         "the list has a row per snippet")
      (let ((first (car items))
            (preview (with-current-buffer (zaxis--session-prev-buf S) (buffer-string))))
        (zaxis-live--check (string-match-p (regexp-quote (car (split-string (zaxis--code first) "\n"))) preview)
                           "the preview shows the first snippet's code")
        (zaxis-live--check (string-match-p (regexp-quote (zaxis--get first 'url)) preview)
                           (format "and where it's from: %s" (zaxis--get first 'url)))
        (zaxis-insert)
        (let ((lines (split-string (with-current-buffer buf (buffer-string)) "\n")))
          (zaxis-live--check (string-prefix-p "    # Source: " (nth 3 lines))
                             (format "a credit comment, indented: %s" (nth 3 lines)))
          (zaxis-live--check (not (seq-some (lambda (l) (string-match-p "^ *>>>" l)) lines))
                             "inserted without >>> prompts")
          (zaxis-live--check (> (length lines) 5) (format "%d lines inserted" (- (length lines) 5))))))))

(princ (if (> zaxis-live--failures 0) (format "%d failed\n" zaxis-live--failures) "live test passed\n"))
(kill-emacs (if (> zaxis-live--failures 0) 1 0))

;;; zaxis-live-test.el ends here
