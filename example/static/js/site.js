// The site's own script: computes the booking total from the data attributes.
document.querySelectorAll("[data-booking]").forEach((box) => {
  const price = parseFloat(box.dataset.price) || 0;
  const perPerson = parseFloat(box.dataset.pricePerPerson) || 0;
  const select = box.querySelector("select");
  const total = box.querySelector("[data-total]");
  const update = () => {
    total.textContent = "€" + (price + perPerson * parseInt(select.value, 10)).toLocaleString("en");
  };
  select.addEventListener("change", update);
  update();
});
