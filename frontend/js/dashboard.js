async function fetchSentimentStats() {
  const resp = await fetch('/sentiment/stats');
  if (!resp.ok) throw new Error('Error fetching sentiment stats');
  return resp.json();
}

async function fetchImpactStats() {
  const resp = await fetch('/impact/stats');
  if (!resp.ok) throw new Error('Error fetching impact stats');
  return resp.json();
}

async function fetchTopImpact(limit = 10) {
  const resp = await fetch(`/impact/top?limit=${limit}&score_type=total`);
  if (!resp.ok) throw new Error('Error fetching top impact');
  return resp.json();
}

function updateLastUpdate() {
  document.getElementById('lastUpdate').innerText = new Date().toLocaleString();
}

async function drawCharts() {
  try {
    const sentimentResp = await fetchSentimentStats();
    const impactResp = await fetchImpactStats();
    const topResp = await fetchTopImpact(10);

    // Sentiment: handle actual API shape: { data: { by_sentiment: { positive, negative, neutral } } }
    const sdata = sentimentResp.data || {};
    const bySent = sdata.by_sentiment || {};
    const pos = bySent.positive || 0;
    const neg = bySent.negative || 0;
    const neu = bySent.neutral || 0;

    const ctxS = document.getElementById('sentimentChart').getContext('2d');
    if (window.sentimentChartInstance) window.sentimentChartInstance.destroy();
    window.sentimentChartInstance = new Chart(ctxS, {
      type: 'pie',
      data: {
        labels: ['Positive', 'Negative', 'Neutral'],
        datasets: [{
          data: [pos, neg, neu],
          backgroundColor: ['#4caf50', '#f44336', '#9e9e9e']
        }]
      }
    });

    // Impact: expect structure { status: 'success', data: { total_count: n, avg_score: n, buckets: [...] } }
    const iData = impactResp.data || {};
    const buckets = iData.top || [];

    // For top impact chart we will use topResp.data array of articles
    // Accept multiple possible field names returned by the API
    const topArticles = topResp.data || [];
    const labels = topArticles.map(a => {
      const title = a.Title || a.title || a.content_hash || a.ContentHash || '';
      return String(title).substring(0, 40);
    });
    const values = topArticles.map(a => {
      // Try various places where the score might be stored
      if (a.impact_score) {
        if (typeof a.impact_score === 'number') return a.impact_score;
        if (a.impact_score.total_score) return a.impact_score.total_score;
      }
      if (typeof a.ImpactScore === 'number') return a.ImpactScore;
      if (a.ImpactScore && typeof a.ImpactScore === 'object' && a.ImpactScore.total_score) return a.ImpactScore.total_score;
      if (typeof a.total_score === 'number') return a.total_score;
      if (typeof a.IIS === 'number') return a.IIS;
      // Some articles may not include a score; return 0 as fallback
      return 0;
    });

    const ctxI = document.getElementById('impactChart').getContext('2d');
    if (window.impactChartInstance) window.impactChartInstance.destroy();

    window.impactChartInstance = new Chart(ctxI, {
      type: 'bar',
      data: {
        labels,
        datasets: [{
          label: 'Impact Score',
          data: values,
          backgroundColor: '#2196f3'
        }]
      },
      options: {
        indexAxis: 'y'
      }
    });

    // Populate top list
    const list = document.getElementById('topImpactList');
    list.innerHTML = '';
    topArticles.forEach(a => {
      const li = document.createElement('li');
      const score = (a.impact_score && (a.impact_score.total_score || a.impact_score)) || 0;
      li.innerHTML = `<strong>${escapeHtml(a.title || a.content_hash)}</strong> — <a href="${a.url || '#'}" target="_blank">ver</a> — score: ${score}`;
      list.appendChild(li);
    });

    updateLastUpdate();
  } catch (err) {
    console.error(err);
    alert('Error cargando datos: ' + err.message);
  }
}

function escapeHtml(text) {
  // Ensure we always operate on a string to avoid "replace of undefined" errors
  text = text == null ? '' : String(text);
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#039;');
}

// Build the top list using DOM APIs to avoid creating HTML from untrusted values
function buildTopList(topArticles) {
  const list = document.getElementById('topImpactList');
  list.innerHTML = '';
    topArticles.forEach(a => {
      const li = document.createElement('li');

      const titleText = a.Title || a.title || a.content_hash || a.ContentHash || '';
      // Determine score using same heuristics as values array
      let score = 0;
      if (a.impact_score) {
        if (typeof a.impact_score === 'number') score = a.impact_score;
        else if (a.impact_score.total_score) score = a.impact_score.total_score;
      }
      if (!score && typeof a.ImpactScore === 'number') score = a.ImpactScore;
      if (!score && a.ImpactScore && a.ImpactScore.total_score) score = a.ImpactScore.total_score;
      if (!score && typeof a.total_score === 'number') score = a.total_score;

      const url = a.URL || a.url || '#';

      const strong = document.createElement('strong');
      strong.textContent = titleText;

      const link = document.createElement('a');
      link.href = url;
      link.target = '_blank';
      link.rel = 'noopener noreferrer';
      link.textContent = 'ver';

      li.appendChild(strong);
      li.appendChild(document.createTextNode(' — '));
      li.appendChild(link);
      li.appendChild(document.createTextNode(' — score: ' + score));

      list.appendChild(li);
    });
}

document.getElementById('refreshBtn').addEventListener('click', drawCharts);

// initial draw
window.addEventListener('load', drawCharts);
