(function() {
  var API = {
    sessions: function() { return fetch('/api/sessions').then(function(r) { return r.json(); }); },
    session: function(id) { return fetch('/api/sessions/' + id).then(function(r) { return r.json(); }); },
    capture: function(sid, cid) { return fetch('/api/captures/' + sid + '/' + cid).then(function(r) { return r.json(); }); }
  };

  var state = { currentSession: null, currentCapture: null };

  function init() {
    document.getElementById('status').textContent = 'Connected';
    loadSessions();
  }

  function loadSessions() {
    API.sessions().then(function(data) {
      var list = document.getElementById('session-list');
      var sessions = data.sessions || [];
      if (sessions.length === 0) {
        list.innerHTML = '<p style="color:#666;font-size:12px">No sessions yet. Use the CLI to capture data.</p>';
        return;
      }
      list.innerHTML = '';
      sessions.forEach(function(s) {
        var div = document.createElement('div');
        div.className = 'session-item';
        var tags = (s.tags || []).map(function(t) { return '<span class="tag">' + t + '</span>'; }).join('');
        div.innerHTML = '<div>' + s.id + '</div><div style="font-size:11px;color:#666">' + (s.captures || []).length + ' captures ' + tags + '</div>';
        div.onclick = function() { selectSession(s); };
        list.appendChild(div);
      });
    }).catch(function(err) {
      document.getElementById('status').textContent = 'Error: ' + err.message;
    });
  }

  function selectSession(session) {
    state.currentSession = session;
    document.querySelectorAll('.session-item').forEach(function(el) { el.classList.remove('active'); });
    event.currentTarget.classList.add('active');

    // Show captures
    var list = document.getElementById('session-list');
    var existing = list.querySelectorAll('.capture-item');
    existing.forEach(function(el) { el.remove(); });

    (session.captures || []).forEach(function(cid) {
      var div = document.createElement('div');
      div.className = 'capture-item';
      div.textContent = cid;
      div.onclick = function(e) { e.stopPropagation(); loadCapture(session.id, cid); };
      event.currentTarget.after(div);
    });
  }

  function loadCapture(sessionId, captureId) {
    API.capture(sessionId, captureId).then(function(data) {
      state.currentCapture = data;
      renderCapture(data);
    });
  }

  function renderCapture(cap) {
    document.getElementById('welcome').style.display = 'none';

    // Capture info
    var infoEl = document.getElementById('capture-info');
    infoEl.style.display = 'block';
    document.getElementById('capture-id').textContent = cap.capture.id;
    document.getElementById('capture-meta').innerHTML =
      metaRow('Device', cap.capture.device) +
      metaRow('Sample Rate', formatRate(cap.capture.sample_rate_hz)) +
      metaRow('Duration', formatDuration(cap.capture.duration_ns)) +
      metaRow('Samples', cap.capture.sample_count);

    // Frames
    var protocols = cap.protocols || [];
    var framesEl = document.getElementById('protocol-container');
    var tbody = document.getElementById('frames-body');
    if (protocols.length > 0 && protocols[0].frames && protocols[0].frames.length > 0) {
      framesEl.style.display = 'block';
      tbody.innerHTML = '';
      protocols.forEach(function(p) {
        (p.frames || []).slice(0, 100).forEach(function(f) {
          var tr = document.createElement('tr');
          var dataStr = Object.keys(f.data || {}).map(function(k) { return k + '=' + f.data[k]; }).join(' ');
          tr.innerHTML = '<td>' + f.index + '</td><td>' + formatDuration(f.start_ns) + '</td><td>' + dataStr + '</td><td>' + (f.annotation || '') + '</td>';
          tbody.appendChild(tr);
        });
      });
    } else {
      framesEl.style.display = 'none';
    }

    // Anomalies
    var anomalies = cap.anomalies || [];
    var anomalyEl = document.getElementById('anomaly-container');
    var anomalyList = document.getElementById('anomaly-list');
    if (anomalies.length > 0) {
      anomalyEl.style.display = 'block';
      anomalyList.innerHTML = '';
      anomalies.forEach(function(a) {
        var div = document.createElement('div');
        div.className = 'anomaly ' + a.severity;
        div.innerHTML = '<strong>[' + a.severity + '] ' + a.type + '</strong>: ' + a.message;
        anomalyList.appendChild(div);
      });
    } else {
      anomalyEl.style.display = 'none';
    }

    // Statistics
    var statsEl = document.getElementById('stats-container');
    statsEl.style.display = 'block';
    var stats = cap.statistics || {};
    document.getElementById('stats-content').innerHTML =
      metaRow('Total Frames', stats.total_frames || 0) +
      metaRow('Anomalies', stats.anomaly_count || 0) +
      ((stats.channel_activity || []).map(function(ch) {
        var freq = ch.frequency_hz ? formatRate(ch.frequency_hz) : '-';
        return metaRow('CH' + ch.id + ' (' + (ch.label || '') + ')', ch.edge_count + ' edges, ' + freq);
      }).join(''));

    // Waveform
    var waveEl = document.getElementById('waveform-container');
    waveEl.style.display = 'block';
    var canvas = document.getElementById('waveform');
    var channels = cap.capture.channels || [];
    var timeAxisH = 30;
    var channelH = 50;
    canvas.width = canvas.parentElement.clientWidth;
    canvas.height = Math.max(100, channels.length * channelH + timeAxisH + 10);
    drawWaveforms(canvas, cap);
  }

  // ── Waveform rendering ────────────────────────────────────────────────────

  // Protocol frame color palette (cycled by protocol index)
  var PROTO_COLORS = [
    { bg: '#0f3460', border: '#e94560' },
    { bg: '#1a1a4e', border: '#4ea8de' },
    { bg: '#2d1b00', border: '#f0a500' },
    { bg: '#0d2b1a', border: '#3ddc84' },
    { bg: '#2b0d2b', border: '#c084fc' }
  ];

  function drawWaveforms(canvas, cap) {
    var durationNs = cap.capture.duration_ns || 1000000;

    // Initialise or reuse view state per canvas
    if (!canvas._wfState) {
      canvas._wfState = {
        viewStart: 0,
        viewEnd: durationNs,
        dragging: false,
        dragStartX: 0,
        dragViewStart: 0,
        dragViewEnd: 0
      };
      attachWaveformEvents(canvas, cap, durationNs);
    } else {
      // Clamp in case a new capture is smaller
      canvas._wfState.viewStart = 0;
      canvas._wfState.viewEnd = durationNs;
    }

    renderWaveform(canvas, cap);
  }

  function attachWaveformEvents(canvas, cap, durationNs) {
    // Mouse-wheel zoom
    canvas.addEventListener('wheel', function(e) {
      e.preventDefault();
      var ws = canvas._wfState;
      var rect = canvas.getBoundingClientRect();
      var mouseX = e.clientX - rect.left;
      var labelW = 80;
      var plotW = canvas.width - labelW;
      var frac = Math.max(0, Math.min(1, (mouseX - labelW) / plotW));
      var span = ws.viewEnd - ws.viewStart;
      var pivot = ws.viewStart + frac * span;

      var factor = e.deltaY > 0 ? 1.3 : (1 / 1.3);
      var newSpan = Math.min(durationNs, Math.max(500, span * factor));
      ws.viewStart = Math.max(0, pivot - frac * newSpan);
      ws.viewEnd = ws.viewStart + newSpan;
      if (ws.viewEnd > durationNs) { ws.viewEnd = durationNs; ws.viewStart = durationNs - newSpan; }
      if (ws.viewStart < 0) ws.viewStart = 0;
      renderWaveform(canvas, cap);
    }, { passive: false });

    // Click-drag pan
    canvas.addEventListener('mousedown', function(e) {
      var ws = canvas._wfState;
      ws.dragging = true;
      ws.dragStartX = e.clientX;
      ws.dragViewStart = ws.viewStart;
      ws.dragViewEnd = ws.viewEnd;
    });
    canvas.addEventListener('mousemove', function(e) {
      var ws = canvas._wfState;
      if (!ws.dragging) return;
      var labelW = 80;
      var plotW = canvas.width - labelW;
      var span = ws.dragViewEnd - ws.dragViewStart;
      var dx = e.clientX - ws.dragStartX;
      var nsPerPx = span / plotW;
      var shift = -dx * nsPerPx;
      var newStart = ws.dragViewStart + shift;
      var newEnd = ws.dragViewEnd + shift;
      if (newStart < 0) { newStart = 0; newEnd = span; }
      if (newEnd > durationNs) { newEnd = durationNs; newStart = durationNs - span; }
      ws.viewStart = newStart;
      ws.viewEnd = newEnd;
      renderWaveform(canvas, cap);
    });
    canvas.addEventListener('mouseup', function() { canvas._wfState.dragging = false; });
    canvas.addEventListener('mouseleave', function() { canvas._wfState.dragging = false; });
  }

  function renderWaveform(canvas, cap) {
    var ws = canvas._wfState;
    var viewStart = ws.viewStart;
    var viewEnd = ws.viewEnd;

    var ctx = canvas.getContext('2d');
    ctx.clearRect(0, 0, canvas.width, canvas.height);

    // Fill background
    ctx.fillStyle = '#111';
    ctx.fillRect(0, 0, canvas.width, canvas.height);

    var timeAxisH = 30;
    var channelH = 50;
    var labelW = 80;

    drawTimeAxis(ctx, viewStart, viewEnd, labelW, canvas.width, timeAxisH);
    drawChannels(ctx, cap, viewStart, viewEnd, labelW, canvas.width, timeAxisH, channelH);
    drawProtocolOverlay(ctx, cap, viewStart, viewEnd, labelW, canvas.width, timeAxisH, channelH);
    drawAnomalyMarkers(ctx, cap, viewStart, viewEnd, labelW, canvas.width, canvas.height);
  }

  function timeToX(t, viewStart, viewEnd, labelW, canvasW) {
    var plotW = canvasW - labelW;
    return labelW + (t - viewStart) / (viewEnd - viewStart) * plotW;
  }

  // ── Time axis ─────────────────────────────────────────────────────────────

  function drawTimeAxis(ctx, viewStart, viewEnd, labelW, canvasW, timeAxisH) {
    var plotW = canvasW - labelW;

    // Axis background
    ctx.fillStyle = '#161616';
    ctx.fillRect(labelW, 0, plotW, timeAxisH);

    // Bottom border of axis
    ctx.strokeStyle = '#555';
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(labelW, timeAxisH);
    ctx.lineTo(canvasW, timeAxisH);
    ctx.stroke();

    // Choose a tick interval that gives ~6-10 ticks
    var span = viewEnd - viewStart;
    var rawInterval = span / 8;
    var magnitude = Math.pow(10, Math.floor(Math.log10(rawInterval)));
    var niceMults = [1, 2, 5, 10, 20, 50, 100, 200, 500];
    var tickInterval = magnitude;
    for (var mi = 0; mi < niceMults.length; mi++) {
      var candidate = magnitude * niceMults[mi];
      if (span / candidate <= 10) { tickInterval = candidate; break; }
    }

    // First tick at a rounded multiple of tickInterval
    var firstTick = Math.ceil(viewStart / tickInterval) * tickInterval;

    ctx.strokeStyle = '#333';
    ctx.fillStyle = '#888';
    ctx.font = '10px monospace';
    ctx.textAlign = 'center';
    ctx.lineWidth = 1;

    for (var t = firstTick; t <= viewEnd; t += tickInterval) {
      var x = timeToX(t, viewStart, viewEnd, labelW, canvasW);
      if (x < labelW || x > canvasW) continue;

      // Grid line (drawn faint across plot area — clipped by later draws)
      ctx.strokeStyle = '#222';
      ctx.beginPath();
      ctx.moveTo(x, timeAxisH);
      ctx.lineTo(x, 9999);
      ctx.stroke();

      // Tick mark on axis
      ctx.strokeStyle = '#555';
      ctx.beginPath();
      ctx.moveTo(x, timeAxisH - 6);
      ctx.lineTo(x, timeAxisH);
      ctx.stroke();

      ctx.fillText(formatDuration(t), x, timeAxisH - 10);
    }

    // Label the axis area separator
    ctx.fillStyle = '#444';
    ctx.textAlign = 'right';
    ctx.fillText('time', labelW - 4, timeAxisH - 10);
  }

  // ── Channel waveforms ────────────────────────────────────────────────────

  function drawChannels(ctx, cap, viewStart, viewEnd, labelW, canvasW, timeAxisH, channelH) {
    var channels = cap.capture.channels || [];
    var stats = cap.statistics || {};
    var activityMap = {};
    (stats.channel_activity || []).forEach(function(ch) { activityMap[ch.id] = ch; });

    channels.forEach(function(ch, i) {
      var y = timeAxisH + i * channelH;
      var midY = y + channelH / 2;
      var hiY = y + 8;
      var loY = y + channelH - 8;

      // Row background (alternating)
      ctx.fillStyle = i % 2 === 0 ? '#131313' : '#111';
      ctx.fillRect(0, y, canvasW, channelH);

      // Label area background
      ctx.fillStyle = '#1a1a1a';
      ctx.fillRect(0, y, labelW, channelH);

      // Channel label
      ctx.fillStyle = '#888';
      ctx.font = 'bold 11px monospace';
      ctx.textAlign = 'left';
      ctx.fillText(ch.label || ('CH' + ch.id), 6, midY - 4);
      ctx.font = '9px monospace';
      ctx.fillStyle = '#555';

      var activity = activityMap[ch.id];
      var isActive = ch.active || (activity && activity.edge_count > 0);

      if (activity && activity.frequency_hz) {
        ctx.fillText(formatRate(activity.frequency_hz), 6, midY + 8);
      } else if (isActive) {
        ctx.fillText('active', 6, midY + 8);
      } else {
        ctx.fillText('idle', 6, midY + 8);
      }

      // Label separator
      ctx.strokeStyle = '#2a2a2a';
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(labelW, y);
      ctx.lineTo(labelW, y + channelH);
      ctx.stroke();

      // Row separator
      ctx.strokeStyle = '#1e1e1e';
      ctx.beginPath();
      ctx.moveTo(0, y + channelH);
      ctx.lineTo(canvasW, y + channelH);
      ctx.stroke();

      // Waveform
      ctx.strokeStyle = isActive ? '#4ea8de' : '#333';
      ctx.lineWidth = 1.5;
      ctx.beginPath();

      var plotW = canvasW - labelW;
      var span = viewEnd - viewStart;

      if (!isActive) {
        // Flat idle line
        ctx.moveTo(labelW, midY);
        ctx.lineTo(canvasW, midY);
        ctx.stroke();
        return;
      }

      // Reconstruct a waveform from edge_count and frequency
      var edgeCount = (activity && activity.edge_count) ? activity.edge_count : 20;
      var freqHz = (activity && activity.frequency_hz) ? activity.frequency_hz : 0;
      var periodNs = freqHz > 0 ? (1e9 / freqHz) : (cap.capture.duration_ns / edgeCount);

      // Draw digital signal: toggle every half-period
      var halfPeriod = periodNs / 2;
      if (halfPeriod < 1) halfPeriod = 1;

      // Align starting edge to view
      var signalStart = 0; // signal starts at t=0
      var edgeIndex = Math.floor((viewStart - signalStart) / halfPeriod);
      var level = edgeIndex % 2 === 0 ? 1 : 0; // 0=low, 1=high
      var tEdge = signalStart + edgeIndex * halfPeriod;

      var firstX = labelW;
      ctx.moveTo(firstX, level === 1 ? hiY : loY);

      var maxEdges = Math.ceil((viewEnd - viewStart) / halfPeriod) + 2;
      for (var ei = 0; ei <= maxEdges; ei++) {
        var edgeT = tEdge + ei * halfPeriod;
        var edgeX = timeToX(edgeT, viewStart, viewEnd, labelW, canvasW);
        if (edgeX > canvasW + 2) break;
        var curLevel = (edgeIndex + ei) % 2 === 0 ? 1 : 0;
        var nextLevel = 1 - curLevel;
        var curY = curLevel === 1 ? hiY : loY;
        var nextY = nextLevel === 1 ? hiY : loY;
        // Horizontal segment at current level
        ctx.lineTo(edgeX, curY);
        // Vertical transition
        ctx.lineTo(edgeX, nextY);
      }
      ctx.stroke();
    });
  }

  // ── Protocol overlay ──────────────────────────────────────────────────────

  function drawProtocolOverlay(ctx, cap, viewStart, viewEnd, labelW, canvasW, timeAxisH, channelH) {
    var protocols = cap.protocols || [];
    var channels = cap.capture.channels || [];

    protocols.forEach(function(proto, pi) {
      var color = PROTO_COLORS[pi % PROTO_COLORS.length];
      var frames = proto.frames || [];

      // Determine which channel row to overlay on (use channel_ids if available)
      var targetRow = 0; // default: first channel row
      if (proto.channel_ids && proto.channel_ids.length > 0) {
        var cid = proto.channel_ids[0];
        for (var ci = 0; ci < channels.length; ci++) {
          if (channels[ci].id === cid) { targetRow = ci; break; }
        }
      }

      var rowY = timeAxisH + targetRow * channelH;
      var frameH = channelH - 16;
      var frameY = rowY + 8;

      frames.forEach(function(f) {
        var fs = f.start_ns || 0;
        var fe = f.end_ns || (fs + 1);

        // Skip if fully outside view
        if (fe < viewStart || fs > viewEnd) return;

        var x1 = timeToX(Math.max(fs, viewStart), viewStart, viewEnd, labelW, canvasW);
        var x2 = timeToX(Math.min(fe, viewEnd), viewStart, viewEnd, labelW, canvasW);
        var w = x2 - x1;
        if (w < 1) w = 1;

        // Frame background
        ctx.fillStyle = color.bg;
        ctx.fillRect(x1, frameY, w, frameH);

        // Frame border
        ctx.strokeStyle = color.border;
        ctx.lineWidth = 1;
        ctx.strokeRect(x1 + 0.5, frameY + 0.5, w - 1, frameH - 1);

        // Annotation text (clipped to box)
        if (w > 16) {
          var label = f.annotation || '';
          if (!label && f.data) {
            label = Object.keys(f.data).map(function(k) { return f.data[k]; }).join(' ');
          }
          ctx.save();
          ctx.beginPath();
          ctx.rect(x1 + 2, frameY, w - 4, frameH);
          ctx.clip();
          ctx.fillStyle = '#e0e0e0';
          ctx.font = '9px monospace';
          ctx.textAlign = 'left';
          ctx.fillText(label, x1 + 3, frameY + frameH / 2 + 4);
          ctx.restore();
        }
      });
    });
  }

  // ── Anomaly markers ───────────────────────────────────────────────────────

  function drawAnomalyMarkers(ctx, cap, viewStart, viewEnd, labelW, canvasW, canvasH) {
    var anomalies = cap.anomalies || [];
    anomalies.forEach(function(a) {
      var t = a.start_ns || a.timestamp_ns || 0;
      if (t < viewStart || t > viewEnd) return;

      var x = timeToX(t, viewStart, viewEnd, labelW, canvasW);
      var color = a.severity === 'error' ? '#e94560'
                : a.severity === 'warning' ? '#f0a500'
                : '#4ea8de';

      // Vertical marker line
      ctx.strokeStyle = color;
      ctx.lineWidth = 1.5;
      ctx.setLineDash([4, 3]);
      ctx.beginPath();
      ctx.moveTo(x, 0);
      ctx.lineTo(x, canvasH);
      ctx.stroke();
      ctx.setLineDash([]);

      // Small diamond at the top
      ctx.fillStyle = color;
      ctx.beginPath();
      ctx.moveTo(x, 4);
      ctx.lineTo(x + 5, 10);
      ctx.lineTo(x, 16);
      ctx.lineTo(x - 5, 10);
      ctx.closePath();
      ctx.fill();
    });
  }

  function metaRow(label, value) {
    return '<div class="meta-row"><span class="meta-label">' + label + '</span><span class="meta-value">' + value + '</span></div>';
  }

  function formatRate(hz) {
    if (!hz) return '-';
    if (hz >= 1e6) return (hz / 1e6).toFixed(1) + ' MHz';
    if (hz >= 1e3) return (hz / 1e3).toFixed(1) + ' kHz';
    return hz + ' Hz';
  }

  function formatDuration(ns) {
    if (!ns) return '-';
    if (ns >= 1e9) return (ns / 1e9).toFixed(2) + ' s';
    if (ns >= 1e6) return (ns / 1e6).toFixed(2) + ' ms';
    if (ns >= 1e3) return (ns / 1e3).toFixed(2) + ' us';
    return ns + ' ns';
  }

  init();
})();
