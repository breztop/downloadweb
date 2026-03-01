/**
 * download.js
 * 下载子页逻辑：加载应用信息、OS 检测、答题验证、触发下载
 */
(function () {
  'use strict';

  // ── 常量 ──────────────────────────────────────
  const DEFAULT_TIMEOUT = 10;

  // 平台展示配置
  const PLAT_META = {
    android: { label: 'Android',    icon: '🤖', badgeCls: 'badge-android' },
    windows: { label: 'Windows',    icon: '🪟', badgeCls: 'badge-windows' },
    macos:   { label: 'macOS',      icon: '🍎', badgeCls: 'badge-other'   },
    linux:   { label: 'Linux',      icon: '🐧', badgeCls: 'badge-other'   },
    ios:     { label: 'iOS',        icon: '📱', badgeCls: 'badge-other'   },
  };

  // ── 状态 ──────────────────────────────────────
  let currentFile    = null;   // 当前等待下载的文件名
  let questionToken  = null;
  let timerInterval  = null;
  let currentTimeout = DEFAULT_TIMEOUT;
  let timeLeft       = DEFAULT_TIMEOUT;
  let appData        = null;   // 从 API 加载的应用数据

  // ── DOM 引用 ───────────────────────────────────
  const overlay       = document.getElementById('modal-overlay');
  const timerBar      = document.getElementById('timer-bar');
  const countdown     = document.getElementById('countdown');
  const modalFormula  = document.getElementById('modal-formula');
  const modalPic      = document.getElementById('modal-pic');
  const modalPicImg   = document.getElementById('modal-pic-img');
  const modalQuestion = document.getElementById('modal-question');
  const modalStatus   = document.getElementById('modal-status');
  const modalInput    = document.getElementById('modal-input');
  const modalHint     = document.getElementById('modal-hint');
  const btnSubmit     = document.getElementById('btn-submit');
  const btnSubmitText = document.getElementById('btn-submit-text');
  const btnRetry      = document.getElementById('btn-retry');
  const btnCancel     = document.getElementById('btn-cancel');

  // ── 工具函数 ───────────────────────────────────
  function escHtml(s) {
    return String(s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  /** 将题目文本中的 ___ 渲染为下划线样式 */
  function renderQuestionText(raw) {
    const esc = raw
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;');
    return esc.replace(/_{3,}/g,
      '<u style="text-decoration:underline;text-underline-offset:3px;text-decoration-color:#5b8eff;color:#5b8eff;font-weight:600;">___</u>');
  }

  function setModalStatus(msg, type /* error|success|info|'' */) {
    modalStatus.textContent = msg;
    modalStatus.className = 'modal-status' + (type ? ' ' + type : '');
  }

  // ── OS 检测 ────────────────────────────────────
  function detectOS() {
    const ua = (navigator.userAgent || '').toLowerCase();
    const pf = (navigator.platform || '').toLowerCase();

    if (/android/.test(ua)) return 'android';
    if (/iphone|ipad|ipod/.test(ua)) return 'ios';
    if (/macintosh|mac os x/.test(ua) && !/mobile/.test(ua)) return 'macos';
    if (/windows/.test(ua) || /win/.test(pf)) return 'windows';
    if (/linux/.test(ua)) return 'linux';
    return null;
  }

  // ── 入口：初始化页面 ───────────────────────────
  async function init() {
    const slug = getSlugFromPath();
    if (!slug) {
      showError('无效的应用地址');
      return;
    }

    try {
      const res = await fetch(`/api/apps/${encodeURIComponent(slug)}`);
      if (res.status === 404) { showError('应用不存在'); return; }
      if (!res.ok) throw new Error('api error');
      appData = await res.json();
    } catch (e) {
      showError('加载应用信息失败，请刷新重试');
      return;
    }

    renderPage(appData);
  }

  function getSlugFromPath() {
    // /dl/:slug
    const m = location.pathname.match(/\/dl\/([^/]+)/);
    return m ? decodeURIComponent(m[1]) : null;
  }

  function showError(msg) {
    document.getElementById('app-name').textContent = '出错了';
    document.getElementById('os-strip').innerHTML =
      `<p style="color:var(--text-2);font-size:.9rem;padding:16px 0;">${escHtml(msg)}</p>`;
  }

  // ── 渲染页面 ───────────────────────────────────
  function renderPage(app) {
    // 更新 <title>
    document.title = `${app.name} — 下载`;

    // logo / 标题
    const logoEl = document.getElementById('app-logo');
    logoEl.textContent = app.icon || app.abbr || app.name.slice(0, 2).toUpperCase();
    document.getElementById('app-name').textContent = app.name;
    document.getElementById('app-tagline').textContent = app.tagline || '';

    const platforms = app.platforms || {}; // { android: {...}, windows: {...} }
    const detectedOS = detectOS();
    const primaryKey  = detectedOS && platforms[detectedOS] ? detectedOS : firstKey(platforms);
    const primaryPlat = primaryKey ? platforms[primaryKey] : null;
    const primaryAvail = primaryPlat ? (primaryPlat.available !== false) : false;

    // OS badge
    const osBadgeEl = document.getElementById('os-badge');
    if (primaryKey) {
      const meta = PLAT_META[primaryKey] || { label: primaryKey, icon: '💾', badgeCls: 'badge-other' };
      const detected = detectedOS === primaryKey;
      osBadgeEl.className = `badge ${meta.badgeCls}`;
      osBadgeEl.textContent = `${meta.icon} ${detected ? '已检测到：' : ''}${meta.label}`;
    }

    // strip title / desc
    document.getElementById('strip-title').textContent = app.name;
    document.getElementById('strip-desc').textContent  = app.desc || '';

    // 主下载按钮
    const dlArea = document.getElementById('dl-area');
    if (primaryPlat) {
      dlArea.innerHTML = buildPrimaryBtn(primaryKey, primaryPlat, primaryAvail);
      if (primaryAvail) {
        dlArea.querySelector('.btn-dl').addEventListener('click', () => {
          openModal(primaryPlat.file);
        });
      }
    } else {
      dlArea.innerHTML = '<p style="color:var(--text-2);font-size:.85rem;">暂无适合当前系统的下载包</p>';
    }

    // 其他版本列表
    const altSection = document.getElementById('alt-section');
    const altKeys = Object.keys(platforms).filter(k => k !== primaryKey);
    if (altKeys.length > 0) {
      let html = `<div class="section-label" style="margin-top:28px;">其他版本</div>
                  <div class="alt-list">`;
      altKeys.forEach(k => {
        const p = platforms[k];
        const meta = PLAT_META[k] || { label: k, icon: '💾' };
        const version = p.version ? `v${p.version}` : '';
        const size    = p.size    ? p.size            : '';
        const meta2   = [version, size, (p.ext || '').toUpperCase()].filter(Boolean).join(' · ');
        html += `
          <div class="alt-row">
            <div class="alt-info">
              <div class="alt-name">${meta.icon} ${escHtml(p.label || meta.label)}</div>
              ${meta2 ? `<div class="alt-meta">${escHtml(meta2)}</div>` : ''}
            </div>
            <button class="btn-alt-dl" data-file="${escHtml(p.file)}"
              aria-label="下载 ${escHtml(p.label || meta.label)} 版本"
              ${p.available === false ? 'disabled style="opacity:.4;cursor:not-allowed;pointer-events:none;"' : ''}>
              ${p.available === false ? '暂不可用' : '下载 ' + ((p.ext || '').toUpperCase() || meta.label)}
              ${p.available !== false ? '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 5v14M5 12l7 7 7-7"/></svg>' : ''}
            </button>
          </div>`;
      });
      html += '</div>';
      altSection.innerHTML = html;
      altSection.querySelectorAll('.btn-alt-dl:not([disabled])').forEach(btn => {
        btn.addEventListener('click', () => openModal(btn.dataset.file));
      });
    }

    // 版本号 footer
    if (primaryPlat && primaryPlat.version) {
      document.getElementById('ver-label').textContent = `最新版本 v${primaryPlat.version}`;
    }
  }

  function buildPrimaryBtn(platKey, plat, available) {
    const meta    = PLAT_META[platKey] || { icon: '💾' };
    const version = plat.version ? `v${plat.version}` : '';
    const size    = plat.size    ? plat.size            : '';
    const subline = [version, size].filter(Boolean).join(' · ');
    if (!available) {
      return `
        <button class="btn-dl disabled" disabled aria-label="文件暂不可用" style="opacity:.45;cursor:not-allowed;">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
               stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/>
          </svg>
          文件暂不可用
          <span style="font-size:.78rem;opacity:.7;font-weight:400;">（请联系管理员）</span>
        </button>`;
    }
    return `
      <button class="btn-dl" type="button" aria-label="下载 ${escHtml(plat.label || platKey)} 安装包">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
             stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M12 3v13M5 12l7 7 7-7M3 21h18"/>
        </svg>
        下载 ${escHtml(plat.label || meta.icon || platKey)}
        ${subline ? `<span style="font-size:.78rem;opacity:.7;font-weight:400;">(${escHtml(subline)})</span>` : ''}
      </button>`;
  }

  function firstKey(obj) {
    const keys = Object.keys(obj || {});
    return keys.length > 0 ? keys[0] : null;
  }

  // ── 模态框：打开 ───────────────────────────────
  async function openModal(filename) {
    currentFile = filename;
    resetModal();
    overlay.classList.add('active');
    document.body.style.overflow = 'hidden';
    await fetchQuestion();
  }

  function closeModal() {
    overlay.classList.remove('active');
    document.body.style.overflow = '';
    clearTimer();
    questionToken = null;
    currentFile   = null;
  }

  function resetModal() {
    clearTimer();
    questionToken = null;

    // 重置进度条
    timerBar.style.transition     = 'none';
    timerBar.style.transform      = 'scaleX(1)';
    timerBar.className            = 'modal-timer-bar';
    countdown.textContent         = currentTimeout + 's';
    countdown.className           = 'modal-countdown';

    // 重置内容区
    modalFormula.hidden           = true;
    modalFormula.innerHTML        = '';
    modalPic.hidden               = true;
    modalPicImg.src               = '';
    modalQuestion.innerHTML       = '加载题目中…';
    modalHint.textContent         = '';
    setModalStatus('', '');

    // 输入框
    modalInput.value              = '';
    modalInput.placeholder        = '请输入答案';
    modalInput.disabled           = false;
    modalInput.className          = 'modal-input';

    // 按钮
    btnSubmit.disabled            = true;
    btnSubmitText.textContent     = '提交答案';
    btnRetry.hidden               = true;
  }

  // ── 获取题目 ───────────────────────────────────
  async function fetchQuestion() {
    setModalStatus('正在获取题目…', 'info');
    try {
      const res = await fetch('/api/question');
      if (res.status === 429) {
        const d = await res.json().catch(() => ({}));
        setModalStatus(`请求过于频繁，请 ${Math.ceil((d.retry_after || 60) / 60)} 分钟后再试`, 'error');
        return;
      }
      if (!res.ok) { setModalStatus('获取题目失败，请重试', 'error'); return; }

      const q = await res.json();
      questionToken = q.question_token;
      renderQuestion(q);
      setModalStatus('', '');
      btnSubmit.disabled = false;
      currentTimeout = Number.isFinite(q.expires_in) && q.expires_in > 0 ? q.expires_in : DEFAULT_TIMEOUT;
      startTimer();
      modalInput.focus();
    } catch (e) {
      setModalStatus('网络错误，请重试', 'error');
    }
  }

  // ── 渲染题目 ───────────────────────────────────
  function renderQuestion(q) {
    // specific 区域（公式 / 代码）
    if (q.specific && q.specific.trim()) {
      modalFormula.hidden = false;
      if (q.specific_type === 'latex') {
        modalFormula.innerHTML = `<div class="katex-render">$$${q.specific}$$</div>`;
        if (window.katex) {
          try {
            katex.render(q.specific, modalFormula.querySelector('.katex-render'), {
              displayMode: true, throwOnError: false
            });
          } catch (_) {}
        }
      } else if (q.specific_type === 'code') {
        const pre = document.createElement('pre');
        pre.textContent = q.specific;
        pre.style.cssText = 'margin:0;white-space:pre-wrap;word-break:break-all;';
        modalFormula.innerHTML = '';
        modalFormula.appendChild(pre);
      } else {
        modalFormula.textContent = q.specific;
      }
    }

    // 图片
    if (q.pic_url && q.pic_url.trim()) {
      modalPic.hidden    = false;
      modalPicImg.src    = q.pic_url;
      modalPicImg.alt    = '题目辅助图片';
    }

    // 题目文本
    modalQuestion.innerHTML = renderQuestionText(q.question || '');

    // placeholder / hint
    modalInput.placeholder  = q.placeholder || '请输入答案';
    modalHint.textContent   = q.hint || '';
  }

  // ── 倒计时 ─────────────────────────────────────
  function startTimer() {
    timeLeft = currentTimeout;
    requestAnimationFrame(() => {
      timerBar.style.transition = `transform ${currentTimeout}s linear`;
      timerBar.style.transform  = 'scaleX(0)';
    });

    timerInterval = setInterval(() => {
      timeLeft--;
      countdown.textContent = timeLeft + 's';
      if (timeLeft <= 3) {
        countdown.className  = 'modal-countdown urgent';
        timerBar.className   = 'modal-timer-bar urgent';
      }
      if (timeLeft <= 0) { clearTimer(); onTimeout(); }
    }, 1000);
  }

  function clearTimer() {
    if (timerInterval) { clearInterval(timerInterval); timerInterval = null; }
  }

  function onTimeout() {
    modalInput.disabled   = true;
    btnSubmit.disabled    = true;
    btnRetry.hidden       = false;
    setModalStatus('已超时，请点击「重新答题」获取新题目', 'info');
  }

  // ── 提交答案 ───────────────────────────────────
  async function submitAnswer() {
    if (btnSubmit.disabled) return;
    const answer = modalInput.value.trim();
    if (!answer) {
      shake(modalInput);
      return;
    }

    btnSubmit.disabled    = true;
    btnSubmitText.textContent = '验证中…';
    setModalStatus('', '');

    try {
      const res = await fetch('/api/verify', {
        method:  'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          question_token: questionToken,
          answer:         answer,
          filename:       currentFile,
        }),
      });
      const data = await res.json();

      // ── 验证通过 ──
      if (res.ok) {
        clearTimer();
        setModalStatus('验证通过！正在下载…', 'success');
        modalInput.disabled       = true;
        btnRetry.hidden           = true;

        const fileToDownload = currentFile;
        const dlToken        = data.download_token;
        setTimeout(() => {
          closeModal();
          triggerDownload(fileToDownload, dlToken);
        }, 700);
        return;
      }

      // ── 令牌过期 / 无效 ──
      if (data.error === 'token_expired' || data.error === 'invalid_token') {
        clearTimer();
        onTimeout();
        return;
      }

      // ── 被限速 ──
      if (data.error === 'rate_limit_exceeded') {
        clearTimer();
        modalInput.disabled = true;
        btnSubmit.disabled  = true;
        btnRetry.hidden     = true;
        setModalStatus(data.message || '请求过于频繁', 'error');
        return;
      }

      // ── 文件不可用 ──
      if (data.error === 'file_not_found') {
        clearTimer();
        modalInput.disabled = true;
        btnSubmit.disabled  = true;
        btnRetry.hidden     = true;
        setModalStatus(data.message || '文件暂不可用，请联系管理员', 'error');
        return;
      }

      // ── 答案错误 ──
      shake(modalInput);
      setModalStatus('答案错误，请重试', 'error');
      btnSubmitText.textContent = '提交答案';
      if (timeLeft > 0) {
        btnSubmit.disabled = false;
        modalInput.focus();
      } else {
        onTimeout();
      }

    } catch (e) {
      setModalStatus('网络错误，请重试', 'error');
      btnSubmitText.textContent = '提交答案';
      if (timeLeft > 0) btnSubmit.disabled = false;
    }
  }

  // ── 触发浏览器下载 ─────────────────────────────
  function triggerDownload(filename, token) {
    const a = document.createElement('a');
    a.href     = `/download/${encodeURIComponent(filename)}?token=${encodeURIComponent(token)}`;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
  }

  // ── 抖动动画 ──────────────────────────────────
  function shake(el) {
    el.classList.remove('shake');
    void el.offsetWidth; // reflow
    el.classList.add('shake');
    el.addEventListener('animationend', () => el.classList.remove('shake'), { once: true });
  }

  // ── 事件绑定 ───────────────────────────────────
  btnSubmit.addEventListener('click', submitAnswer);

  btnRetry.addEventListener('click', () => {
    resetModal();
    fetchQuestion();
  });

  btnCancel.addEventListener('click', closeModal);

  overlay.addEventListener('click', e => {
    if (e.target === overlay) closeModal();
  });

  modalInput.addEventListener('keydown', e => {
    if (e.key === 'Enter') submitAnswer();
  });

  document.addEventListener('keydown', e => {
    if (e.key === 'Escape' && overlay.classList.contains('active')) closeModal();
  });

  // ── 启动 ─────────────────────────────────────
  init();

})();
