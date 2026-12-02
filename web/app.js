// Estado global simple para la UI.
const state = {
  usuarios: [],
  catalogo: [],
  carrito: [],
  ordenes: [],
  editandoId: null,
};

const $ = (id) => document.getElementById(id);
const fmtMoney = (n) => `Bs ${Number(n || 0).toFixed(2)}`;

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
    ...options,
  });
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = text; }
  if (!res.ok) {
    const msg = data?.error?.message || data?.error || data?.message || `Error HTTP ${res.status}`;
    throw new Error(msg);
  }
  return data;
}

function showGlobalAlert(msg, type = 'ok') {
  const el = $('globalAlert');
  el.textContent = msg;
  el.className = `px-4 py-2 rounded text-sm ${type === 'error' ? 'bg-red-100 text-red-800' : 'bg-green-100 text-green-800'}`;
  el.classList.remove('hidden');
  setTimeout(() => el.classList.add('hidden'), 4000);
}

// ---------- Tabs ----------
document.querySelectorAll('.tab-btn').forEach((btn) => {
  btn.addEventListener('click', () => {
    document.querySelectorAll('.tab-btn').forEach(b => { b.classList.remove('tab-active'); b.classList.add('tab-inactive'); });
    btn.classList.add('tab-active'); btn.classList.remove('tab-inactive');
    document.querySelectorAll('.tab-panel').forEach(p => p.classList.add('hidden'));
    $(`tab-${btn.dataset.tab}`).classList.remove('hidden');
  });
});

// ---------- Usuarios ----------
async function cargarUsuarios() {
  state.usuarios = await api('/api/usuarios');
  renderUsuarios();
  renderSelectoresUsuarios();
}

function renderUsuarios() {
  const tbody = $('usuariosBody');
  tbody.innerHTML = state.usuarios.map(u => `
    <tr class="border-b">
      <td class="py-2">${u.id}</td>
      <td>${escapeHtml(u.nombre)}</td>
      <td>${escapeHtml(u.correo)}</td>
      <td>
        <button onclick="toggleUsuarioActivo(${u.id})" class="inline-flex items-center gap-2" title="${u.activo ? 'Desactivar usuario' : 'Activar usuario'}">
          <span class="relative inline-flex h-5 w-9 items-center rounded-full transition-colors ${u.activo ? 'bg-green-500' : 'bg-slate-300'}">
            <span class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform ${u.activo ? 'translate-x-4' : 'translate-x-1'}"></span>
          </span>
          <span class="text-xs ${u.activo ? 'text-green-700' : 'text-slate-500'}">${u.activo ? 'Activo' : 'Inactivo'}</span>
        </button>
      </td>
      <td>${fmtMoney(u.saldo)}</td>
      <td class="space-x-2">
        <button class="text-blue-600" onclick="editarUsuario(${u.id})">Editar</button>
      </td>
    </tr>`).join('');
}

function renderSelectoresUsuarios() {
  const activos = state.usuarios.filter(u => u.activo);
  const options = '<option value="">Selecciona un usuario...</option>' +
    activos.map(u => `<option value="${u.id}">${escapeHtml(u.nombre)} (${fmtMoney(u.saldo)})</option>`).join('');
  $('compradorSelect').innerHTML = options;
  $('chatUsuarioSelect').innerHTML = '<option value="">Selecciona un usuario...</option>' + activos.map(u => `<option value="${u.id}">${escapeHtml(u.nombre)}</option>`).join('');
  actualizarSaldoComprador();
}

function actualizarSaldoComprador() {
  const id = Number($('compradorSelect').value);
  const u = state.usuarios.find(x => x.id === id);
  $('saldoComprador').textContent = u ? fmtMoney(u.saldo) : 'Bs 0.00';
}

$('compradorSelect').addEventListener('change', actualizarSaldoComprador);

$('usuarioForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const payload = {
    nombre: $('nombre').value.trim(),
    correo: $('correo').value.trim(),
    activo: $('activo').checked,
    saldo: parseFloat($('saldo').value || '0'),
  };
  try {
    if (state.editandoId) {
      await api(`/api/usuarios/${state.editandoId}`, { method: 'PUT', body: JSON.stringify(payload) });
      showGlobalAlert('Usuario actualizado correctamente');
    } else {
      await api('/api/usuarios', { method: 'POST', body: JSON.stringify(payload) });
      showGlobalAlert('Usuario creado correctamente');
    }
    resetUsuarioForm();
    await cargarUsuarios();
  } catch (err) { showGlobalAlert(err.message, 'error'); }
});

window.editarUsuario = (id) => {
  const u = state.usuarios.find(x => x.id === id);
  if (!u) return;
  state.editandoId = id;
  $('usuarioId').value = id;
  $('nombre').value = u.nombre;
  $('correo').value = u.correo;
  $('saldo').value = u.saldo;
  $('activo').checked = !!u.activo;
  $('formTitulo').textContent = 'Editar usuario';
  $('cancelarEdicion').classList.remove('hidden');
};

window.eliminarUsuario = async (id) => {
  if (!confirm('¿Desactivar este usuario?')) return;
  try {
    await api(`/api/usuarios/${id}`, { method: 'DELETE' });
    showGlobalAlert('Usuario desactivado');
    if (state.editandoId === id) resetUsuarioForm();
    await cargarUsuarios();
  } catch (err) { showGlobalAlert(err.message, 'error'); }
};

window.toggleUsuarioActivo = async (id) => {
  const u = state.usuarios.find(x => x.id === id);
  if (!u) return;
  const nuevoEstado = !u.activo;
  try {
    await api(`/api/usuarios/${id}`, {
      method: 'PUT',
      body: JSON.stringify({ nombre: u.nombre, correo: u.correo, activo: nuevoEstado, saldo: u.saldo }),
    });
    showGlobalAlert(nuevoEstado ? 'Usuario activado' : 'Usuario desactivado');
    if (state.editandoId === id) $('activo').checked = nuevoEstado;
    await cargarUsuarios();
  } catch (err) { showGlobalAlert(err.message, 'error'); }
};

function resetUsuarioForm() {
  state.editandoId = null;
  $('usuarioForm').reset();
  $('activo').checked = true;
  $('saldo').value = 0;
  $('formTitulo').textContent = 'Crear usuario';
  $('cancelarEdicion').classList.add('hidden');
}
$('cancelarEdicion').addEventListener('click', resetUsuarioForm);
$('refrescarUsuarios').addEventListener('click', cargarUsuarios);

// ---------- Catálogo / Carrito / Órdenes ----------
async function cargarCatalogo() {
  const q = $('buscarProducto')?.value.trim() || '';
  const tienda = $('filtroTienda')?.value || '';
  const categoria = $('filtroCategoria')?.value.trim() || '';
  const params = new URLSearchParams();
  if (q) params.set('q', q);
  if (tienda) params.set('tienda', tienda);
  if (categoria) params.set('categoria', categoria);
  const qs = params.toString() ? `?${params.toString()}` : '';
  state.catalogo = await api(`/api/catalogo${qs}`);
  poblarFiltroTiendas(state.catalogo);
  renderCatalogo();
}

function poblarFiltroTiendas(productos) {
  const select = $('filtroTienda');
  if (!select) return;
  const actual = select.value;
  const conocidas = Array.from(select.options).map(o => o.value).filter(Boolean);
  const nuevas = productos.map(p => p.tienda).filter(Boolean);
  const tiendas = [...new Set([...conocidas, ...nuevas])].sort();
  const opciones = ['<option value="">Todas las tiendas</option>']
    .concat(tiendas.map(t => `<option value="${escapeHtml(t)}">${escapeHtml(t)}</option>`));
  select.innerHTML = opciones.join('');
  if (actual) select.value = actual;
}

function renderCatalogo() {
  $('catalogoBody').innerHTML = state.catalogo.map(p => `
    <tr class="border-b">
      <td class="py-2"><div class="font-medium">${escapeHtml(p.nombre)}</div><div class="text-xs text-slate-500">${escapeHtml(p.categoria)}</div></td>
      <td>${escapeHtml(p.tienda)}</td>
      <td>${fmtMoney(p.precio)}</td>
      <td>${p.stock} ${p.disponible ? '<span class="text-green-600 text-xs">(disp.)</span>' : '<span class="text-red-600 text-xs">(agotado)</span>'}</td>
      <td><input type="number" min="1" value="1" class="w-16 border rounded px-1 py-1" id="qty-${p.id}" ${!p.disponible ? 'disabled' : ''}></td>
      <td><button class="bg-slate-800 text-white px-2 py-1 rounded text-xs ${!p.disponible ? 'opacity-50 cursor-not-allowed' : ''}" ${!p.disponible ? 'disabled' : ''} onclick="agregarCarrito(${p.id})">Agregar</button></td>
    </tr>`).join('');
}

window.agregarCarrito = (productoId) => {
  const p = state.catalogo.find(x => x.id === productoId);
  if (!p) return;
  const qty = Math.max(1, parseInt($(`qty-${productoId}`).value || '1', 10));
  const existente = state.carrito.find(i => i.producto_id === productoId);
  if (existente) existente.cantidad += qty;
  else state.carrito.push({ producto_id: p.id, nombre: p.nombre, precio: p.precio, cantidad: qty });
  renderCarrito();
};

function renderCarrito() {
  const cont = $('carritoItems');
  if (state.carrito.length === 0) { cont.innerHTML = '<div class="text-slate-500">Carrito vacío.</div>'; $('carritoTotal').textContent = 'Bs 0.00'; return; }
  cont.innerHTML = state.carrito.map((i, idx) => `
    <div class="flex justify-between items-center border rounded p-2">
      <div><div class="font-medium">${escapeHtml(i.nombre)}</div><div class="text-xs text-slate-500">${i.cantidad} x ${fmtMoney(i.precio)}</div></div>
      <div class="flex items-center gap-2"><span>${fmtMoney(i.cantidad * i.precio)}</span><button class="text-red-600" onclick="quitarCarrito(${idx})">Quitar</button></div>
    </div>`).join('');
  const total = state.carrito.reduce((a, i) => a + i.cantidad * i.precio, 0);
  $('carritoTotal').textContent = fmtMoney(total);
}

window.quitarCarrito = (idx) => { state.carrito.splice(idx, 1); renderCarrito(); };

$('buscarBtn').addEventListener('click', () => cargarCatalogo($('buscarProducto').value.trim()));
$('refrescarOrdenes').addEventListener('click', cargarOrdenes);

$('confirmarOrden').addEventListener('click', async () => {
  const usuarioId = Number($('compradorSelect').value);
  const alertEl = $('ordenAlert');
  alertEl.classList.add('hidden');
  if (!usuarioId) return mostrarOrdenAlert('Selecciona un usuario comprador activo.', true);
  if (state.carrito.length === 0) return mostrarOrdenAlert('El carrito está vacío.', true);
  const payload = { usuario_id: usuarioId, items: state.carrito.map(i => ({ producto_id: i.producto_id, cantidad: i.cantidad })) };
  try {
    const resp = await api('/api/ordenes', { method: 'POST', body: JSON.stringify(payload) });
    mostrarOrdenAlert(`Orden #${resp.id} creada. Total ${fmtMoney(resp.total)}. Nuevo saldo: ${fmtMoney(resp.nuevo_saldo)}.`, false);
    state.carrito = [];
    renderCarrito();
    await Promise.all([cargarUsuarios(), cargarCatalogo($('buscarProducto').value.trim()), cargarOrdenes()]);
  } catch (err) {
    mostrarOrdenAlert(err.message, true);
    await Promise.all([cargarUsuarios(), cargarCatalogo($('buscarProducto').value.trim()), cargarOrdenes()]);
  }
});

function mostrarOrdenAlert(msg, error) {
  const el = $('ordenAlert');
  el.textContent = msg;
  el.className = `mt-4 p-3 rounded text-sm ${error ? 'bg-red-100 text-red-800' : 'bg-green-100 text-green-800'}`;
  el.classList.remove('hidden');
}

async function cargarOrdenes() {
  state.ordenes = await api('/api/ordenes');
  renderOrdenes();
}

function renderOrdenes() {
  $('ordenesList').innerHTML = state.ordenes.length ? state.ordenes.map(o => `
    <div class="border rounded p-3">
      <div class="flex justify-between"><span class="font-medium">Orden #${o.id}</span><span>${fmtMoney(o.total)}</span></div>
      <div class="text-xs text-slate-500">Usuario ${o.usuario_id} · ${o.estado} · ${new Date(o.created_at).toLocaleString()}</div>
      <div class="text-xs mt-1">${o.items.map(i => `Prod ${i.producto_id} x${i.cantidad} (${fmtMoney(i.subtotal)})`).join(', ')}</div>
    </div>`).join('') : '<div class="text-slate-500">Sin órdenes registradas.</div>';
}

// ---------- Chat ----------
$('chatForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const mensaje = $('chatInput').value.trim();
  if (!mensaje) return;
  const usuarioId = Number($('chatUsuarioSelect').value || 0);
  if (!usuarioId) {
    appendChat('Selecciona un usuario en el selector para iniciar el chat.', 'bot');
    return;
  }
  appendChat(mensaje, 'user');
  $('chatInput').value = '';
  try {
    const resp = await api('/api/chat', { method: 'POST', body: JSON.stringify({ usuario_id: usuarioId, mensaje }) });
    appendChat(resp.respuesta || 'Sin respuesta', 'bot', resp.herramientas_usadas || []);
    if (resp.orden_creada || (resp.herramientas_usadas || []).includes('crear_orden')) {
      await Promise.all([cargarUsuarios(), cargarCatalogo($('buscarProducto').value.trim()), cargarOrdenes()]);
    }
  } catch (err) {
    appendChat(`Error: ${err.message}`, 'bot');
  }
});

function appendChat(text, who, herramientas = []) {
  const box = $('chatBox');
  const wrap = document.createElement('div');
  wrap.className = `max-w-[85%] ${who === 'user' ? 'ml-auto' : ''}`;

  const div = document.createElement('div');
  div.className = `p-3 rounded text-sm whitespace-pre-wrap ${who === 'user' ? 'chat-bubble-user' : 'chat-bubble-bot'}`;
  div.textContent = text;
  wrap.appendChild(div);

  if (who === 'bot' && Array.isArray(herramientas) && herramientas.length > 0) {
    const tags = document.createElement('div');
    tags.className = 'flex flex-wrap gap-1 mt-1';
    herramientas.forEach(h => {
      const tag = document.createElement('span');
      tag.className = 'text-[11px] px-2 py-0.5 rounded bg-teal-100 text-teal-800';
      tag.textContent = h;
      tags.appendChild(tag);
    });
    wrap.appendChild(tags);
  }

  box.appendChild(wrap);
  box.scrollTop = box.scrollHeight;
}

function escapeHtml(s) {
  return String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}

// ---------- Init ----------
async function init() {
  try {
    await Promise.all([cargarUsuarios(), cargarCatalogo(), cargarOrdenes()]);
    appendChat('Hola, soy el asistente de compras. Puedo ayudarte a buscar productos por nombre, categoría, tienda o presupuesto.', 'bot');
  } catch (err) {
    showGlobalAlert('Error inicializando la interfaz: ' + err.message, 'error');
  }
}
init();
