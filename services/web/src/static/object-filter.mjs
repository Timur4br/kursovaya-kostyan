const $ = (id) => document.getElementById(id);

export function setupObjectFilter(excluded, names, onChange) {
  const control = $('exclusions');
  const button = $('exclude-button');
  const menu = $('exclude-menu');
  const options = $('object-options');
  const search = $('object-search');
  const tags = $('excluded-tags');
  const label = (id) => names.get(id) || `Объект № ${id}`;

  function showMenu(open) {
    button.setAttribute('aria-expanded', String(open));
    menu.hidden = !open;
    if (open) {
      search.value = '';
      options.scrollTop = 0;
      filterOptions();
      search.focus({ preventScroll: true });
    }
  }
  function filterOptions() {
    const query = search.value.trim().toLowerCase();
    let found = false;
    for (const option of options.children) {
      option.hidden = !option.textContent.toLowerCase().includes(query);
      if (!option.hidden) found = true;
    }
    $('no-objects').hidden = found;
  }
  function renderTags() {
    tags.replaceChildren('Скрыты');
    tags.hidden = !excluded.size;
    for (const id of excluded) {
      const tag = document.createElement('button');
      tag.type = 'button';
      tag.textContent = `${label(id)} ×`;
      tag.setAttribute('aria-label', `Показать ${label(id)}`);
      tag.addEventListener('click', () => {
        excluded.delete(id);
        const input = options.querySelector(`input[value="${id}"]`);
        if (input) input.checked = false;
        renderTags();
        onChange();
      });
      tags.append(tag);
    }
  }
  button.addEventListener('click', () => showMenu(menu.hidden));
  document.addEventListener('click', (event) => {
    if (!menu.hidden && !control.contains(event.target)) showMenu(false);
  });
  control.addEventListener('focusout', (event) => {
    if (event.relatedTarget && !control.contains(event.relatedTarget)) showMenu(false);
  });
  control.addEventListener('keydown', (event) => {
    if (event.key === 'Enter' && event.target === search) event.preventDefault();
    if (event.key === 'Escape' && !menu.hidden) {
      event.preventDefault();
      showMenu(false);
      button.focus();
    }
  });
  search.addEventListener('input', filterOptions);
  options.addEventListener('change', ({ target }) => {
    const id = Number(target.value);
    if (target.checked) excluded.add(id);
    else excluded.delete(id);
    renderTags();
    onChange();
  });

  return function renderObjectFilter(events) {
    showMenu(false);
    options.replaceChildren();
    const ids = [...new Set(events.map((event) => event.object_id))];
    ids.sort((a, b) => label(a).localeCompare(label(b), 'ru'));
    for (const id of ids) {
      const option = document.createElement('label');
      const input = document.createElement('input');
      input.type = 'checkbox';
      input.value = id;
      input.checked = excluded.has(id);
      option.append(input, label(id));
      options.append(option);
    }
    renderTags();
  };
}
