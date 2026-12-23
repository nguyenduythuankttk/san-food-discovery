package com.pbl4.food.v2.ui.seller

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.pbl4.food.v2.R
import android.content.Context
import com.pbl4.food.v2.data.AddressHit
import com.pbl4.food.v2.data.AddressSearch
import com.pbl4.food.v2.data.AppGraph
import com.pbl4.food.v2.data.ErrorMessages
import com.pbl4.food.v2.data.FoodOption
import com.pbl4.food.v2.data.LatLng
import com.pbl4.food.v2.data.MyStore
import com.pbl4.food.v2.data.OwnMenuItem
import com.pbl4.food.v2.data.StoreImageRef
import com.pbl4.food.v2.data.StoreInput
import com.pbl4.food.v2.data.distanceMeters
import com.pbl4.food.v2.data.isStorePhone
import com.pbl4.food.v2.data.normalizeTime
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Chưa có vị trí lẫn quán: mở bản đồ ở Đà Nẵng (nơi demo), như Trang chủ. */
internal val DefaultStoreLocation = LatLng(16.0544, 108.2022)

/** Chạy [block], lỗi thì đổi sang câu hiển thị. */
private suspend fun <T> attempt(block: suspend () -> T): Result<T> = runCatching { block() }.onFailure { if (it is kotlinx.coroutines.CancellationException) throw it }

// ======================= Quán của tôi =======================

data class MyStoreState(
    val loading: Boolean = true,
    val errorRes: Int? = null,
    val isSeller: Boolean = false,
    val mine: MyStore? = null,
    val menu: List<OwnMenuItem> = emptyList(),
    val sizeNames: Map<String, String> = emptyMap(),
    /** đang gửi 1 thao tác (thêm / sửa / xoá món, bỏ quán, thành chủ quán) */
    val busy: Boolean = false,
    /** câu báo 1 lần (toast) */
    val messageRes: Int? = null,
    val foods: List<FoodOption> = emptyList(),
    val qr: String? = null,
)

class MyStoreViewModel : ViewModel() {
    private val _state = MutableStateFlow(MyStoreState())
    val state: StateFlow<MyStoreState> = _state.asStateFlow()
    private var search: Job? = null

    fun load() {
        _state.update { it.copy(loading = it.mine == null, errorRes = null, isSeller = AppGraph.auth.currentRole() == "seller") }
        if (!_state.value.isSeller) return _state.update { it.copy(loading = false) }
        viewModelScope.launch {
            attempt {
                val mine = AppGraph.seller.myStore()
                val menu = if (mine.store != null) AppGraph.seller.menu() else emptyList()
                val sizes = _state.value.sizeNames.ifEmpty { runCatching { AppGraph.seller.sizeNames() }.getOrDefault(emptyMap()) }
                _state.update { it.copy(loading = false, mine = mine, menu = menu, sizeNames = sizes) }
            }.onFailure { e -> _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) } }
        }
    }

    fun becomeSeller() = act {
        AppGraph.auth.becomeSeller()
        _state.update { it.copy(messageRes = R.string.seller_now) }
        load()
    }

    fun setAvailable(item: OwnMenuItem, available: Boolean) = act {
        AppGraph.seller.setAvailable(item, available)
        reloadMenu()
    }

    fun remove(item: OwnMenuItem) = act {
        AppGraph.seller.removeMenu(item)
        reloadMenu()
    }

    private fun validPrice(price: String): Long? {
        val amount = parsePrice(price)
        if (amount == null) _state.update { it.copy(messageRes = R.string.error_price) }
        return amount
    }

    fun addDish(food: FoodOption, size: String, price: String, onDone: () -> Unit) {
        val amount = validPrice(price) ?: return
        act {
            AppGraph.seller.addMenu(food.id, size, amount)
            reloadMenu()
            onDone()
        }
    }

    /**
     * S1 Sửa giá món: [price] = chữ người dùng gõ ("35.000"); chỉ gửi trường đã đổi. Không đổi gì thì đóng luôn.
     * Giá ≤ 0 / trống -> câu error_price (server cũng trả "price must be greater than 0").
     */
    fun editMenu(item: OwnMenuItem, price: String, available: Boolean, onDone: () -> Unit) {
        val amount = validPrice(price) ?: return
        val newPrice = amount.takeIf { it != serverPrice(item.price) }
        val newAvailable = available.takeIf { it != item.available }
        if (newPrice == null && newAvailable == null) return onDone()
        act {
            AppGraph.seller.updateMenu(item, newPrice, newAvailable)
            reloadMenu()
            onDone()
        }
    }

    /** Tìm món trong danh mục (chờ 300 ms sau lần gõ cuối). */
    fun searchFoods(q: String) {
        search?.cancel()
        search = viewModelScope.launch {
            delay(300)
            attempt { AppGraph.seller.foods(q) }.onSuccess { foods -> _state.update { it.copy(foods = foods) } }
        }
    }

    fun showQr() = act {
        val content = AppGraph.seller.qrContent()
        _state.update { it.copy(qr = content) }
    }

    fun hideQr() = _state.update { it.copy(qr = null) }

    fun leave(onDone: () -> Unit) = act {
        AppGraph.seller.leave()
        _state.update { it.copy(mine = null, menu = emptyList(), messageRes = R.string.mystore_left) }
        onDone()
        load()
    }

    /** "Huỷ yêu cầu" (đang chờ) / "Đã hiểu" (bị từ chối): xoá yêu cầu nhận quán rồi tải lại -> màn chưa có quán. */
    fun dropClaim() = act {
        AppGraph.seller.dropClaim()
        _state.update { it.copy(mine = it.mine?.copy(claim = null)) }
        load()
    }

    fun consumeMessage() = _state.update { it.copy(messageRes = null) }

    private suspend fun reloadMenu() {
        val menu = AppGraph.seller.menu()
        _state.update { it.copy(menu = menu) }
    }

    private fun act(block: suspend () -> Unit) {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true) }
        viewModelScope.launch {
            attempt { block() }.onFailure { e -> _state.update { it.copy(messageRes = ErrorMessages.of(e)) } }
            _state.update { it.copy(busy = false) }
        }
    }
}

// ======================= Thêm / sửa quán =======================

data class StoreFormState(
    val loading: Boolean = true,
    val edit: Boolean = false,
    val storeId: Long? = null,
    val name: String = "",
    val address: String = "",
    val phone: String = "",
    val openTime: String = "06:00",
    val closeTime: String = "22:00",
    val location: LatLng = DefaultStoreLocation,
    /** đổi khi cần dời bản đồ tới [location] (mở màn, bấm "Vị trí của tôi"); kéo bản đồ thì không đổi */
    val jump: Int = 0,
    /** sửa quán: ảnh đang có trên server (xoá / thêm có hiệu lực ngay) */
    val images: List<StoreImageRef> = emptyList(),
    /** thêm quán: link ảnh đã tải lên /uploads, gửi kèm lúc tạo quán */
    val newImageUrls: List<String> = emptyList(),
    val uploading: Boolean = false,
    val saving: Boolean = false,
    val errorRes: Int? = null,
    val done: Boolean = false,
    /** "Tìm địa chỉ này trên bản đồ": đang tìm; [addressHits] = nhiều nơi khớp, chờ chọn 1 */
    val findingAddress: Boolean = false,
    val addressHits: List<AddressHit> = emptyList(),
    val addressErrorRes: Int? = null,
    /** sửa quán: địa chỉ + ghim đang lưu trên server, để biết có đổi không */
    val savedAddress: String = "",
    val savedLocation: LatLng? = null,
    /** hộp "Ghim đúng chỗ quán chưa?" đang mở */
    val confirmPin: Boolean = false,
)

/** Hỏi lại vị trí ghim trước khi lưu: quán mới, hoặc sửa mà đổi địa chỉ / dời ghim (> 5 m, bản đồ tự lệch vài cm khi mở). */
internal fun pinNeedsCheck(s: StoreFormState): Boolean =
    !s.edit || s.address.trim() != s.savedAddress.trim() || s.savedLocation?.let { distanceMeters(it, s.location) > 5 } ?: true

class StoreFormViewModel : ViewModel() {
    private val _state = MutableStateFlow(StoreFormState())
    val state: StateFlow<StoreFormState> = _state.asStateFlow()

    /** Mở màn: sửa = đọc quán của tôi; thêm = form trống ở [here] (vị trí máy, nếu có). */
    fun start(edit: Boolean) {
        _state.value = StoreFormState(edit = edit, loading = edit)
        if (!edit) return
        viewModelScope.launch {
            attempt {
                val st = AppGraph.seller.myStore().store ?: error("no store")
                val images = AppGraph.seller.images(st.id)
                _state.update {
                    it.copy(
                        loading = false, storeId = st.id, name = st.name, address = st.address, phone = st.phone.orEmpty(),
                        openTime = st.openTime, closeTime = st.closeTime, location = LatLng(st.latitude, st.longitude),
                        jump = it.jump + 1, images = images, savedAddress = st.address, savedLocation = LatLng(st.latitude, st.longitude),
                    )
                }
            }.onFailure { e -> _state.update { it.copy(loading = false, errorRes = ErrorMessages.of(e)) } }
        }
    }

    fun update(f: (StoreFormState) -> StoreFormState) = _state.update { f(it).copy(errorRes = null) }

    /** Kéo bản đồ: ghim ở giữa là vị trí quán. */
    fun moveTo(p: LatLng) = _state.update { it.copy(location = p) }

    /** "Vị trí của tôi": dời bản đồ tới vị trí máy. */
    fun jumpTo(p: LatLng) = _state.update { it.copy(location = p, jump = it.jump + 1) }

    fun setAddress(v: String) = update { it.copy(address = v.take(255), addressHits = emptyList(), addressErrorRes = null) }

    /** Dời ghim theo địa chỉ đang gõ: 1 kết quả thì dời luôn, nhiều kết quả thì hiện danh sách cho chọn. */
    fun findAddress(context: Context) {
        val address = _state.value.address
        if (_state.value.findingAddress) return
        if (address.isBlank()) return _state.update { it.copy(addressErrorRes = R.string.storeform_address_required) }
        _state.update { it.copy(findingAddress = true, addressHits = emptyList(), addressErrorRes = null) }
        viewModelScope.launch {
            val result = attempt { AddressSearch.find(context, address) }
            _state.update { it.copy(findingAddress = false) }
            if (_state.value.address != address) return@launch // đã gõ địa chỉ khác trong lúc tìm
            result.onSuccess { hits ->
                when (hits.size) {
                    0 -> _state.update { it.copy(addressErrorRes = R.string.storeform_address_not_found) }
                    1 -> jumpTo(hits.single().location)
                    else -> _state.update { it.copy(addressHits = hits) }
                }
            }.onFailure { e -> _state.update { it.copy(addressErrorRes = ErrorMessages.of(e)) } }
        }
    }

    fun pickAddress(hit: AddressHit) {
        _state.update { it.copy(addressHits = emptyList()) }
        jumpTo(hit.location)
    }

    fun closeConfirm() = _state.update { it.copy(confirmPin = false) }

    fun addPhoto(jpeg: ByteArray) {
        if (_state.value.uploading) return
        _state.update { it.copy(uploading = true, errorRes = null) }
        viewModelScope.launch {
            attempt {
                if (_state.value.edit) {
                    AppGraph.seller.addImage(jpeg)
                    val images = AppGraph.seller.images(_state.value.storeId ?: return@attempt)
                    _state.update { it.copy(images = images) }
                } else {
                    val url = AppGraph.seller.upload(jpeg)
                    _state.update { it.copy(newImageUrls = it.newImageUrls + url) }
                }
            }.onFailure { e -> _state.update { it.copy(errorRes = ErrorMessages.of(e)) } }
            _state.update { it.copy(uploading = false) }
        }
    }

    fun removePhoto(index: Int) {
        val s = _state.value
        if (!s.edit) return _state.update { it.copy(newImageUrls = it.newImageUrls.filterIndexed { i, _ -> i != index }) }
        val img = s.images.getOrNull(index) ?: return
        viewModelScope.launch {
            attempt { AppGraph.seller.deleteImage(img.id) }
                .onSuccess { _state.update { it.copy(images = it.images - img) } }
                .onFailure { e -> _state.update { it.copy(errorRes = ErrorMessages.of(e)) } }
        }
    }

    /** [pinChecked] = đã bấm "Đúng rồi, lưu" ở hộp hỏi vị trí ghim. */
    fun save(pinChecked: Boolean = false) {
        val s = _state.value
        if (s.saving) return
        val open = normalizeTime(s.openTime)
        val close = normalizeTime(s.closeTime)
        val err = when {
            s.name.isBlank() -> R.string.storeform_name_required
            s.address.isBlank() -> R.string.storeform_address_required
            open == null || close == null -> R.string.storeform_time_invalid
            s.phone.isNotBlank() && !isStorePhone(s.phone) -> R.string.profile_phone_invalid
            else -> null
        }
        if (err != null) return _state.update { it.copy(errorRes = err) }
        if (!pinChecked && pinNeedsCheck(s)) return _state.update { it.copy(confirmPin = true) }
        val input = StoreInput(s.name, s.address, s.phone, s.location.latitude, s.location.longitude, open!!, close!!)
        _state.update { it.copy(saving = true, errorRes = null, confirmPin = false) }
        viewModelScope.launch {
            attempt {
                if (s.edit) AppGraph.seller.update(input) else AppGraph.seller.create(input, s.newImageUrls)
            }.onSuccess { _state.update { it.copy(saving = false, done = true) } }
                .onFailure { e -> _state.update { it.copy(saving = false, errorRes = ErrorMessages.of(e)) } }
        }
    }
}

// ======================= Nhận quán có sẵn =======================

data class ClaimState(
    /** đã có quán / đang chờ nhận quán khác: không cho gửi, hiện câu này thay cho form */
    val blockedRes: Int? = null,
    /** quán đang nhận (GET /stores/:id) cho thẻ đầu màn: địa chỉ, ảnh; null khi chưa tải / lỗi (thẻ chỉ có tên) */
    val store: com.pbl4.food.v2.data.Store? = null,
    val phone: String = "",
    val note: String = "",
    val imageUrls: List<String> = emptyList(),
    val uploading: Boolean = false,
    val sending: Boolean = false,
    val errorRes: Int? = null,
    val done: Boolean = false,
)

class ClaimStoreViewModel : ViewModel() {
    private val _state = MutableStateFlow(ClaimState())
    val state: StateFlow<ClaimState> = _state.asStateFlow()

    /** Mở màn: form trống; đã có quán hoặc đang chờ duyệt thì báo ngay, khỏi điền form rồi mới bị từ chối. */
    fun reset(storeId: Long) {
        _state.value = ClaimState()
        viewModelScope.launch {
            attempt { AppGraph.stores.get(storeId) }.onSuccess { st -> _state.update { it.copy(store = st) } }
        }
        viewModelScope.launch {
            attempt { AppGraph.seller.myStore() }.onSuccess { mine ->
                val blocked = when {
                    mine.store != null -> R.string.error_already_owner
                    mine.claim?.rejected == false -> R.string.error_claim_pending
                    else -> null
                }
                _state.update { it.copy(blockedRes = blocked) }
            }
        }
    }

    fun update(f: (ClaimState) -> ClaimState) = _state.update { f(it).copy(errorRes = null) }

    fun addPhoto(jpeg: ByteArray) {
        if (_state.value.uploading || _state.value.imageUrls.size >= MAX_CLAIM_PHOTOS) return
        _state.update { it.copy(uploading = true, errorRes = null) }
        viewModelScope.launch {
            attempt { AppGraph.seller.upload(jpeg) }
                .onSuccess { url -> _state.update { it.copy(imageUrls = it.imageUrls + url) } }
                .onFailure { e -> _state.update { it.copy(errorRes = ErrorMessages.of(e)) } }
            _state.update { it.copy(uploading = false) }
        }
    }

    fun removePhoto(index: Int) = _state.update { it.copy(imageUrls = it.imageUrls.filterIndexed { i, _ -> i != index }) }

    fun send(storeId: Long) {
        val s = _state.value
        if (s.sending) return
        val err = when {
            !isStorePhone(s.phone) -> R.string.profile_phone_invalid
            s.imageUrls.isEmpty() -> R.string.claim_photo_required
            else -> null
        }
        if (err != null) return _state.update { it.copy(errorRes = err) }
        _state.update { it.copy(sending = true, errorRes = null) }
        viewModelScope.launch {
            attempt { AppGraph.seller.claim(storeId, s.phone, s.note, s.imageUrls) }
                .onSuccess { _state.update { it.copy(sending = false, done = true) } }
                .onFailure { e -> _state.update { it.copy(sending = false, errorRes = ErrorMessages.of(e)) } }
        }
    }

    companion object {
        const val MAX_CLAIM_PHOTOS = 3
    }
}

/** Ảnh quán tối đa khi tạo (server nhận ≤ 10). */
internal const val MAX_STORE_PHOTOS = 6
