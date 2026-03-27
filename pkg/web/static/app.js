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

    // Waveform placeholder
    var waveEl = document.getElementById('waveform-container');
    waveEl.style.display = 'block';
    var canvas = document.getElementById('waveform');
    canvas.width = canvas.parentElement.clientWidth;
    canvas.height = Math.max(100, (cap.capture.channels || []).length * 50 + 20);
    drawWaveformPlaceholder(canvas, cap);
  }

  function drawWaveformPlaceholder(canvas, cap) {
    var ctx = canvas.getContext('2d');
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    var channels = cap.capture.channels || [];
    var rowH = 40;
    var margin = 10;

    channels.forEach(function(ch, i) {
      var y = margin + i * (rowH + 10);
      // Label
      ctx.fillStyle = '#888';
      ctx.font = '11px monospace';
      ctx.fillText(ch.label || ('CH' + ch.id), 4, y + rowH / 2 + 4);

      // Draw a representative waveform line
      ctx.strokeStyle = ch.active ? '#4ea8de' : '#333';
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      var startX = 60;
      var endX = canvas.width - 10;
      ctx.moveTo(startX, y + rowH / 2);
      if (ch.active) {
        // Simulate some activity
        var step = (endX - startX) / 80;
        for (var x = startX; x < endX; x += step) {
          var high = Math.random() > 0.4;
          ctx.lineTo(x, high ? y + 5 : y + rowH - 5);
          ctx.lineTo(x + step * 0.8, high ? y + 5 : y + rowH - 5);
        }
      } else {
        ctx.lineTo(endX, y + rowH / 2);
      }
      ctx.stroke();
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
